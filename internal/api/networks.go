package api

import (
	"errors"
	"net/http"
	"sort"
)

var errPartialInventory = errors.New("ZeroTier inventory is unavailable")
var errPartialAWG = errors.New("AmneziaWG inventory is unavailable")

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	status, err := s.zt.Status()
	if err != nil {
		writeError(w, http.StatusBadGateway, "could not reach the zerotier controller: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, status)
}

// The owner sees ungrouped networks here. Shared networks are
// listed separately through the membership-checked group endpoint.
func (s *Server) handleListNetworks(w http.ResponseWriter, r *http.Request) {
	networks, err := s.personalNetworks(currentCaller(r))
	if err == errPartialInventory {
		w.Header().Set("X-Orbit-Incomplete", "zerotier")
	} else if err == errPartialAWG {
		w.Header().Set("X-Orbit-Incomplete", "amneziawg")
	} else if err != nil {
		writeError(w, http.StatusBadGateway, "could not list networks: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, networks)
}

// personalNetworks is shared by handleListNetworks and the MCP
// list_networks tool.
func (s *Server) personalNetworks(u caller) ([]map[string]any, error) {
	if !u.owner {
		return []map[string]any{}, nil
	}
	assigned, err := s.orgs.AssignedNetworkIDs()
	if err != nil {
		return nil, err
	}
	networks, err := s.listNetworks(u, func(id string) bool { return !assigned[id] })
	sort.Slice(networks, func(i, j int) bool { return toString(networks[i]["name"]) < toString(networks[j]["name"]) })
	return networks, err
}

func (s *Server) listNetworks(u caller, include func(string) bool) ([]map[string]any, error) {
	ids, err := s.ztIDs()
	if err != nil && s.awg == nil {
		return nil, err
	}
	networks := make([]map[string]any, 0, len(ids))
	var partial error
	if s.awg != nil {
		nets, awgErr := s.awg.Inventory()
		if awgErr != nil {
			if s.zt == nil || err != nil {
				return nil, awgErr
			}
			partial = errPartialAWG
		}
		for _, n := range nets {
			if include(n.ID) {
				networks = append(networks, awgSummary(n))
			}
		}
	}
	if err != nil {
		return networks, errPartialInventory
	}
	for _, id := range ids {
		if !include(id) {
			continue
		}
		net, err := s.zt.GetNetwork(id)
		if err != nil || net == nil {
			continue
		}
		if members, err := s.zt.ListMemberIDs(id); err == nil {
			net["memberCount"] = len(members)
		}
		net["engine"] = "zerotier"
		networks = append(networks, u.networkView(net))
	}
	return networks, partial
}

type createNetworkRequest struct {
	Engine string `json:"engine"`
	Name   string `json:"name"`
	Subnet string `json:"subnet"`
}

func (s *Server) handleCreateNetwork(w http.ResponseWriter, r *http.Request) {
	var req createNetworkRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Engine == "amneziawg" && !s.ownerSession(r) {
		writeError(w, 403, "access denied")
		return
	}
	net, err := s.createWithEngine(req.Name, req.Subnet, req.Engine)
	if err != nil {
		networkError(w, err)
		return
	}
	s.audit.Record(userFromContext(r), "created network", toString(net["name"])+" ("+toString(net["nwid"])+")", "")
	writeJSON(w, http.StatusCreated, net)
}

func (s *Server) handleGetNetwork(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	net, err := s.network(id)
	if isAWG(id) && err != nil && err != errNetworkMissing {
		networkError(w, err)
		return
	}
	if err != nil {
		writeError(w, http.StatusNotFound, "network not found")
		return
	}
	writeJSON(w, http.StatusOK, currentCaller(r).networkView(net))
}

// AWG permits renaming only. ZeroTier receives its own partial update.
func (s *Server) handleUpdateNetwork(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var fields map[string]any
	if err := decodeJSON(r, &fields); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if isAWG(id) {
		if len(fields) != 1 || fields["name"] == nil {
			writeError(w, 400, "invalid request body")
			return
		}
		if err := s.awg.Rename(id, toString(fields["name"])); err != nil {
			networkError(w, err)
			return
		}
		s.audit.Record(userFromContext(r), "updated network", id, "name")
		s.handleGetNetwork(w, r)
		return
	}
	if err := s.checkNetworkUpdate(id, fields); err != nil {
		networkError(w, err)
		return
	}
	net, err := s.zt.UpsertNetwork(id, fields)
	if err != nil {
		writeError(w, http.StatusBadGateway, "could not update network: "+err.Error())
		return
	}
	s.audit.Record(userFromContext(r), "updated network", toString(net["name"])+" ("+id+")", changedFieldNames(fields))
	writeJSON(w, http.StatusOK, net)
}

func (s *Server) handleDeleteNetwork(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name := id
	if net, err := s.network(id); err == nil {
		name = toString(net["name"]) + " (" + id + ")"
	}
	if err := s.deleteNetwork(id); err != nil {
		writeError(w, http.StatusBadGateway, "could not delete network: "+err.Error())
		return
	}
	s.audit.Record(userFromContext(r), "deleted network", name, "")
	writeJSON(w, http.StatusOK, nil)
}

// All callers hold networkMu. A future network using this ID must not
// inherit an old organization's access.
func (s *Server) deleteNetwork(id string) error {
	if isAWG(id) {
		if err := s.awg.Delete(id); err != nil {
			return err
		}
	} else if err := s.zt.DeleteNetwork(id); err != nil {
		return err
	}
	return s.orgs.UnassignNetwork(id)
}

func changedFieldNames(fields map[string]any) string {
	names := make([]string, 0, len(fields))
	for k := range fields {
		names = append(names, k)
	}
	sort.Strings(names)
	out := ""
	for i, n := range names {
		if i > 0 {
			out += ", "
		}
		out += n
	}
	return out
}

func toString(v any) string {
	s, _ := v.(string)
	return s
}
