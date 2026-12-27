package api

import (
	"net/http"
	"strings"

	"github.com/antonio-damaso/ztpanel/internal/orgsvc"
)

// Keep the roster private. Consumers only need the organization name and
// bindings to open its networks. The store returns a fresh snapshot per read.
func (s *Server) organizationsFor(u caller) ([]*orgsvc.Organization, error) {
	orgs, err := s.orgs.Visible(u.username, u.owner)
	if err != nil {
		return nil, err
	}
	if !u.owner {
		for _, org := range orgs {
			org.Members = []orgsvc.Member{}
		}
	}
	return orgs, nil
}

func (s *Server) organizationFor(u caller, id string) (*orgsvc.Organization, error) {
	org, err := s.orgs.Get(id)
	if !u.owner {
		if err != nil || !org.HasMember(u.username) {
			return nil, orgsvc.ErrForbidden
		}
		org.Members = []orgsvc.Member{}
	}
	return org, err
}

func (s *Server) handleListOrganizations(w http.ResponseWriter, r *http.Request) {
	orgs, err := s.organizationsFor(currentCaller(r))
	if err != nil {
		writeError(w, 500, "could not list organizations")
		return
	}
	writeJSON(w, 200, orgs)
}

func (s *Server) checkGroupNetwork(w http.ResponseWriter, id string) bool {
	if !s.validNetworkID(id) {
		writeError(w, 400, "Invalid network or member ID.")
		return false
	}
	if _, err := s.network(id); err != nil {
		if isAWG(id) && err != errNetworkMissing {
			networkError(w, err)
			return false
		}
		writeError(w, 404, "network not found")
		return false
	}
	return true
}

func (s *Server) handleCreateOrganization(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string `json:"name"`
		NetworkID string `json:"networkId"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, 400, "organization name is required")
		return
	}
	if req.NetworkID != "" {
		s.networkMu.Lock()
		defer s.networkMu.Unlock()
		if !s.checkGroupNetwork(w, req.NetworkID) {
			return
		}
	}
	org, err := s.orgs.CreateWithNetwork(strings.TrimSpace(req.Name), userFromContext(r), req.NetworkID)
	if err == orgsvc.ErrNetworkMoved {
		writeError(w, 409, "network group changed")
		return
	}

	if err != nil {
		writeError(w, 500, "could not create organization")
		return
	}
	s.audit.Record(userFromContext(r), "created organization", org.Name, "")
	if req.NetworkID != "" {
		s.audit.Record(userFromContext(r), "assigned network to organization", req.NetworkID+" to "+org.Name, "")
	}
	writeJSON(w, 201, org)
}

func (s *Server) requestedOrganization(w http.ResponseWriter, r *http.Request) *orgsvc.Organization {
	org, err := s.organizationFor(currentCaller(r), r.PathValue("orgId"))
	switch err {
	case nil:
		return org
	case orgsvc.ErrForbidden:
		writeError(w, 403, "access denied")
	case orgsvc.ErrNotFound:
		writeError(w, 404, "organization not found")
	default:
		writeError(w, 500, "could not load organization")
	}
	return nil
}

func (s *Server) handleGetOrganization(w http.ResponseWriter, r *http.Request) {
	if org := s.requestedOrganization(w, r); org != nil {
		writeJSON(w, 200, org)
	}
}

func (s *Server) handleRenameOrganization(w http.ResponseWriter, r *http.Request) {
	var req struct{ Name string }
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, 400, "organization name is required")
		return
	}
	name := strings.TrimSpace(req.Name)
	id := r.PathValue("orgId")
	if err := s.orgs.Rename(id, name); err != nil {
		if err == orgsvc.ErrNotFound {
			writeError(w, 404, "organization not found")
			return
		}
		writeError(w, 500, "could not rename organization")
		return
	}
	s.audit.Record(userFromContext(r), "renamed organization", id, name)
	writeJSON(w, 200, nil)
}

func (s *Server) handleDeleteOrganization(w http.ResponseWriter, r *http.Request) {
	org := s.requestedOrganization(w, r)
	if org == nil {
		return
	}
	if err := s.orgs.Delete(org.ID); err != nil {
		writeError(w, 500, "could not delete organization")
		return
	}
	s.audit.Record(userFromContext(r), "deleted organization", org.Name, "")
	writeJSON(w, 200, nil)
}

func (s *Server) handleAddOrgMember(w http.ResponseWriter, r *http.Request) {
	org := s.requestedOrganization(w, r)
	if org == nil {
		return
	}
	var req struct {
		Username string `json:"username"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Username == "" {
		writeError(w, 400, "username is required")
		return
	}
	s.accountMu.Lock()
	defer s.accountMu.Unlock()
	user, err := s.users.Lookup(req.Username)
	if err != nil {
		writeError(w, 404, "user not found")
		return
	}
	// Old clients may still send ADMIN. Membership only grants viewing.
	if err := s.orgs.AddMember(org.ID, user.Name, orgsvc.RoleUser); err != nil {
		writeError(w, 409, "could not add member: "+err.Error())
		return
	}
	s.audit.Record(userFromContext(r), "added org member", user.Name+" to "+org.Name, string(orgsvc.RoleUser))
	writeJSON(w, 200, nil)
}

func (s *Server) handleRemoveOrgMember(w http.ResponseWriter, r *http.Request) {
	org := s.requestedOrganization(w, r)
	if org == nil {
		return
	}
	username := r.PathValue("username")
	if err := s.orgs.RemoveMember(org.ID, username); err != nil {
		writeError(w, 404, "member not found")
		return
	}
	s.audit.Record(userFromContext(r), "removed org member", username+" from "+org.Name, "")
	writeJSON(w, 200, nil)
}

func (s *Server) handleListOrgNetworks(w http.ResponseWriter, r *http.Request) {
	org := s.requestedOrganization(w, r)
	if org == nil {
		return
	}
	networks, err := s.organizationNetworks(currentCaller(r), org)
	if err == errPartialInventory {
		w.Header().Set("X-Orbit-Incomplete", "zerotier")
	} else if err == errPartialAWG {
		w.Header().Set("X-Orbit-Incomplete", "amneziawg")
	} else if err != nil {
		writeError(w, 502, "could not list networks")
		return
	}
	writeJSON(w, 200, networks)
}

func (s *Server) organizationNetworks(u caller, org *orgsvc.Organization) ([]map[string]any, error) {
	belongs := map[string]bool{}
	for _, id := range org.NetworkIDs {
		belongs[id] = true
	}
	return s.listNetworks(u, func(id string) bool { return belongs[id] })
}

func (s *Server) handleAssignNetworkToOrg(w http.ResponseWriter, r *http.Request) {
	s.networkMu.Lock()
	defer s.networkMu.Unlock()
	org := s.requestedOrganization(w, r)
	if org == nil {
		return
	}
	id := r.PathValue("nwid")
	if !s.checkGroupNetwork(w, id) {
		return
	}
	var source *string
	if r.URL.Query().Has("from") {
		value := r.URL.Query().Get("from")
		source = &value
	}
	if err := s.orgs.AssignNetworkFrom(org.ID, id, source); err != nil {
		if err == orgsvc.ErrNetworkMoved {
			writeError(w, 409, "network group changed")
			return
		}
		if err == orgsvc.ErrNotFound {
			writeError(w, 404, "organization not found")
			return
		}
		writeError(w, 500, "could not assign network")
		return
	}
	s.audit.Record(userFromContext(r), "assigned network to organization", id+" to "+org.Name, "")
	writeJSON(w, 200, nil)
}

func (s *Server) handleUnassignNetworkFromOrg(w http.ResponseWriter, r *http.Request) {
	org := s.requestedOrganization(w, r)
	if org == nil {
		return
	}
	id := r.PathValue("nwid")
	if err := s.orgs.UnassignFrom(org.ID, id); err != nil {
		if err == orgsvc.ErrNotFound {
			writeError(w, 404, "network not found in organization")
			return
		}
		writeError(w, 500, "could not unassign network")
		return
	}
	s.audit.Record(userFromContext(r), "removed network from organization", id+" from "+org.Name, "")
	writeJSON(w, 200, nil)
}
