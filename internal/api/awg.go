package api

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/antonio-damaso/ztpanel/internal/awg"
)

var errNetworkMissing = errors.New("network not found")

func (s *Server) engines() string {
	if s.zt == nil {
		return "amneziawg"
	}
	if s.awg == nil {
		return "zerotier"
	}
	return "both"
}

func isAWG(id string) bool { return awg.ValidID(id) }

func (s *Server) validNetworkID(id string) bool {
	return (s.zt != nil && networkIDPattern.MatchString(id)) || (s.awg != nil && isAWG(id))
}
func (s *Server) ztIDs() ([]string, error) {
	if s.zt == nil {
		return nil, nil
	}
	return s.zt.ListNetworkIDs()
}

// Do not serialize hub state into REST, MCP, or the activity log.
func awgSummary(n awg.Network) map[string]any {
	return map[string]any{"nwid": n.ID, "name": n.Name, "engine": "amneziawg", "private": true, "memberCount": len(n.Peers),
		"routes": []any{map[string]any{"target": n.Prefix.String(), "via": nil}}}
}

func (s *Server) network(id string) (map[string]any, error) {
	if !s.validNetworkID(id) {
		return nil, errNetworkMissing
	}
	if isAWG(id) {
		nets, err := s.awg.Inventory()
		if err != nil {
			return nil, err
		}
		for _, n := range nets {
			if n.ID == id {
				return awgSummary(n), nil
			}
		}
		return nil, errNetworkMissing
	}
	n, err := s.zt.GetNetwork(id)
	if n != nil {
		n["engine"] = "zerotier"
	}
	return n, err
}

func (s *Server) awgMembers(id string) ([]map[string]any, error) {
	nets, err := s.awg.Inventory()
	if err != nil {
		return nil, err
	}
	for _, n := range nets {
		if n.ID != id {
			continue
		}
		hs, err := s.awg.Handshakes()
		now := time.Now().Unix()
		rows := make([]map[string]any, 0, len(n.Peers))
		for _, p := range n.Peers {
			stamp, ok := hs[p.Public]
			rows = append(rows, map[string]any{"engine": "amneziawg", "name": p.Name, "address": p.ID,
				"ipAssignments": []string{p.IP.String()}, "monitor": p.Monitor, "handshake": stamp,
				"recentHandshake": stamp > 0 && stamp <= now && now-stamp < 180, "peerUnavailable": err != nil || !ok || stamp > now})
		}
		return rows, nil
	}
	return nil, errNetworkMissing
}

// AmneziaWG for Windows uses the file stem as a tunnel name (32 ASCII characters).
var invalidTunnelChars = regexp.MustCompile(`[^a-zA-Z0-9_=+.-]+`)
var reservedTunnelName = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])(\.|$)`)

func profileFilename(name, ip string) string {
	name = strings.TrimSuffix(strings.TrimSpace(name), ".conf")
	name = strings.Trim(invalidTunnelChars.ReplaceAllString(name, "_"), "._")
	if name == "" {
		name = "device-" + ip
	}
	if reservedTunnelName.MatchString(name) {
		name = "_" + name
	}
	return strings.TrimRight(name[:min(len(name), 32)], ".") + ".conf"
}

func (s *Server) handleEnroll(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !isAWG(id) {
		writeError(w, 404, "network not found")
		return
	}
	if r.Header.Get("X-Orbit-Action") != "enroll" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		writeError(w, 403, "invalid request")
		return
	}
	var input struct {
		Name, IP string
		Monitor  bool
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if decodeJSON(r, &input) != nil {
		writeError(w, 400, "invalid request body")
		return
	}
	p, cfg, err := s.awg.Enroll(id, input.Name, input.IP, input.Monitor)
	if err != nil {
		networkError(w, err)
		return
	}
	s.audit.Record(userFromContext(r), "added AmneziaWG device", p.ID+" on "+id, "")
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Orbit-Device-ID", p.ID)
	w.Header().Set("Content-Disposition", "attachment; filename=\""+profileFilename(p.Name, p.IP.String())+"\"")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write([]byte(cfg))
}

func (s *Server) handleRevoke(w http.ResponseWriter, r *http.Request) {
	id, peer := r.PathValue("id"), r.PathValue("peer")
	if !isAWG(id) {
		writeError(w, 404, "network not found")
		return
	}
	if err := s.awg.Revoke(id, peer); err != nil {
		networkError(w, err)
		return
	}
	s.audit.Record(userFromContext(r), "revoked AmneziaWG device", peer+" on "+id, "")
	writeJSON(w, 200, nil)
}
