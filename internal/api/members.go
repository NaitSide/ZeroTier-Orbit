package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/antonio-damaso/ztpanel/internal/ztapi"
)

func (s *Server) handleListMembers(w http.ResponseWriter, r *http.Request) {
	members, err := s.loadMembers(r.Context(), r.PathValue("id"))
	if err == errNetworkMissing {
		writeError(w, 404, "network not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadGateway, "could not list members")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	u := currentCaller(r)
	if isAWG(r.PathValue("id")) && u.owner && !u.bearer {
		port, rx, tx := s.awg.Traffic()
		if port != 0 {
			w.Header().Set("X-Orbit-UDP-Port", strconv.Itoa(int(port)))
			w.Header().Set("X-Orbit-UDP-Rx", strconv.FormatUint(rx, 10))
			w.Header().Set("X-Orbit-UDP-Tx", strconv.FormatUint(tx, 10))
		}
	}
	writeJSON(w, http.StatusOK, u.membersView(members))
}

// MCP uses the same ordering and peer availability semantics as the web UI.
func (s *Server) networkMembers(networkID string) ([]map[string]any, error) {
	return s.loadMembers(context.Background(), networkID)
}

func (s *Server) loadMembers(parent context.Context, networkID string) ([]map[string]any, error) {
	if isAWG(networkID) {
		return s.awgMembers(networkID)
	}
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	ids, err := s.zt.ListMemberIDsContext(ctx, networkID)
	if err != nil {
		return nil, err
	}
	if ids == nil {
		return nil, errors.New("missing controller member list")
	}
	addresses := make([]string, 0, len(ids))
	for addr := range ids {
		addresses = append(addresses, addr)
	}
	slices.Sort(addresses)
	members := make([]map[string]any, len(addresses))
	if len(members) == 0 {
		return members, nil
	}

	// ZeroTier returns IDs and revisions, not full records. Bound parallel reads
	// and keep a slot per ID so completion order cannot reorder the table.
	const parallel = 4
	var next atomic.Int64
	var workers sync.WaitGroup
	for range min(parallel, len(addresses)) {
		workers.Go(func() {
			for ctx.Err() == nil {
				i := int(next.Add(1) - 1)
				if i >= len(addresses) {
					return
				}
				member, err := s.zt.GetMemberContext(ctx, networkID, addresses[i])
				if err != nil {
					var apiErr *ztapi.APIError
					if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
						continue // Removed since the list was read.
					}
					cancel(err)
					return
				}
				if member == nil || member["address"] != addresses[i] {
					cancel(errors.New("invalid controller member record"))
					return
				}
				members[i] = member
			}
		})
	}
	workers.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	members = slices.DeleteFunc(members, func(m map[string]any) bool { return m == nil })

	// Read connectivity last. An unavailable peer snapshot is distinct from a
	// successful empty one. Keep names, approval and IPs in either case.
	peers, err := s.zt.PeersContext(ctx)
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	available := err == nil && peers != nil
	byAddr := make(map[string]map[string]any, len(peers))
	for _, peer := range peers {
		if addr := toString(peer["address"]); addr != "" {
			byAddr[addr] = peer
		} else {
			available = false
		}
	}
	for _, member := range members {
		delete(member, "peer")
		delete(member, "peerUnavailable")
		if !available {
			member["peerUnavailable"] = true
		} else if peer := byAddr[toString(member["address"])]; peer != nil {
			member["peer"] = peer
		}
	}
	return members, nil
}

func (s *Server) handleGetMember(w http.ResponseWriter, r *http.Request) {
	networkID, addr := r.PathValue("id"), r.PathValue("addr")
	member, err := s.zt.GetMember(networkID, addr)
	if err != nil {
		writeError(w, http.StatusNotFound, "member not found")
		return
	}
	writeJSON(w, http.StatusOK, currentCaller(r).memberView(member))
}

// handleUpdateMember forwards a partial member object to the
// controller (authorized, activeBridge, name, ipAssignments, ...).
func (s *Server) handleUpdateMember(w http.ResponseWriter, r *http.Request) {
	networkID, addr := r.PathValue("id"), r.PathValue("addr")
	var fields map[string]any
	if err := decodeJSON(r, &fields); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	member, err := s.zt.UpsertMember(networkID, addr, fields)
	if err != nil {
		writeError(w, http.StatusBadGateway, "could not update member: "+err.Error())
		return
	}
	s.audit.Record(userFromContext(r), "updated member", addr+" on "+networkID, changedFieldNames(fields))
	writeJSON(w, http.StatusOK, member)
}

func (s *Server) handleDeleteMember(w http.ResponseWriter, r *http.Request) {
	networkID, addr := r.PathValue("id"), r.PathValue("addr")
	if err := s.zt.DeleteMember(networkID, addr); err != nil {
		writeError(w, http.StatusBadGateway, "could not delete member: "+err.Error())
		return
	}
	s.audit.Record(userFromContext(r), "removed member", addr+" from "+networkID, "")
	writeJSON(w, http.StatusOK, nil)
}
