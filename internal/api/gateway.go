package api

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"regexp"
	"time"
)

const orbitVersion = "0.1.28"

var networkIDPattern = regexp.MustCompile("^[0-9a-f]{16}$")
var memberIDPattern = regexp.MustCompile("^[0-9a-f]{10}$")
var errGatewayUnavailable = errors.New("Gateway service unavailable. Check the host and refresh.")

func (s *Server) ownerSession(r *http.Request) bool {
	u := currentCaller(r)
	return u.owner && !u.bearer
}

type gatewayState struct {
	Configured bool   `json:"configured"`
	Healthy    bool   `json:"healthy"`
	Network    string `json:"network"`
	Gateway    string `json:"gateway"`
	Node       string `json:"node"`
	Warning    bool   `json:"warning"`
	Error      string `json:"error,omitempty"`
}

func (s *Server) gateway(action, network string) (gatewayState, error) {
	var state gatewayState
	conn, err := net.DialTimeout("unix", s.gatewaySocket, 2*time.Second)
	if err != nil {
		return state, errGatewayUnavailable
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(95 * time.Second))
	if err = json.NewEncoder(conn).Encode(map[string]string{"action": action, "network": network}); err != nil {
		return state, errGatewayUnavailable
	}
	if err = json.NewDecoder(io.LimitReader(conn, 4096)).Decode(&state); err != nil {
		return state, errGatewayUnavailable
	}
	if state.Error != "" {
		return state, errors.New(state.Error)
	}
	if state.Configured && !networkIDPattern.MatchString(state.Network) {
		return state, errGatewayUnavailable
	}
	return state, nil
}

// Network writes and gateway transitions share a lock. A generic API token or
// MCP client must not alter an active gateway or authorize new users on it.
func (s *Server) mayWrite(id, member string, owner bool) error {
	if !networkIDPattern.MatchString(id) || member != "" && !memberIDPattern.MatchString(member) {
		return errors.New("Invalid network or member ID.")
	}
	if s.gatewaySocket == "" {
		return nil
	}
	state, err := s.gateway("guard", "")
	if err != nil {
		return err
	}
	if state.Configured && state.Network == id && (!owner || member == "" || state.Node == member) {
		return errors.New("This network is protected while the gateway is enabled.")
	}
	return nil
}

func (s *Server) networkWrite(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.networkMu.Lock()
		defer s.networkMu.Unlock()
		if id := r.PathValue("id"); id != "" {
			if isAWG(id) {
				if s.awg == nil || !s.ownerSession(r) || r.PathValue("addr") != "" {
					writeError(w, 403, "access denied")
					return
				}
			} else if s.zt == nil {
				writeError(w, 404, "network not found")
				return
			} else if err := s.mayWrite(id, r.PathValue("addr"), s.ownerSession(r)); err != nil {
				writeError(w, http.StatusConflict, err.Error())
				return
			}
		}
		next(w, r)
	}
}

func (s *Server) handleGateway(w http.ResponseWriter, r *http.Request) {
	if !s.ownerSession(r) {
		writeError(w, 403, "owner session required")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	username := userFromContext(r)
	action, network := "status", ""
	if r.Method == http.MethodPost {
		if r.Header.Get("X-Orbit-Action") != "gateway" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			writeError(w, 403, "invalid request")
			return
		}
		var req struct{ Action, Network, Password string }
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if decodeJSON(r, &req) != nil || (req.Action != "enable" && req.Action != "disable") || !networkIDPattern.MatchString(req.Network) {
			writeError(w, 400, "Invalid gateway request.")
			return
		}
		if !s.gatewayLimiter.Allow(username) {
			writeError(w, 429, "Too many attempts. Try again in a minute.")
			return
		}
		u, err := s.users.Authenticate(username, req.Password)
		if err != nil || !u.Owner || u.MustChangePassword {
			writeError(w, 403, "Incorrect password.")
			return
		}
		action, network = req.Action, req.Network
		s.networkMu.Lock()
		defer s.networkMu.Unlock()
	}
	state, err := s.gateway(action, network)
	if err != nil {
		if action != "status" {
			s.audit.Record(username, "gateway operation failed", network, action)
		}
		writeError(w, 503, err.Error())
		return
	}
	if action == "status" {
		ids, err := s.zt.ListNetworkIDs()
		if err != nil && !state.Configured {
			writeError(w, 502, "Cannot load networks.")
			return
		}
		choices := []map[string]string{}
		for _, id := range ids {
			n, err := s.zt.GetNetwork(id)
			if err == nil && n["private"] == true && networkIDPattern.MatchString(id) {
				choices = append(choices, map[string]string{"id": id, "name": toString(n["name"])})
			}
		}
		writeJSON(w, 200, map[string]any{"state": state, "networks": choices})
		return
	}
	s.audit.Record(username, "changed internet gateway", network, action)
	writeJSON(w, 200, state)
}
