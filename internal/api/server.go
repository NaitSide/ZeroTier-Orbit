// Package api serves Orbit's authenticated network management API.
package api

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/antonio-damaso/ztpanel/internal/apitoken"
	"github.com/antonio-damaso/ztpanel/internal/auditsvc"
	"github.com/antonio-damaso/ztpanel/internal/authsvc"
	"github.com/antonio-damaso/ztpanel/internal/awg"
	"github.com/antonio-damaso/ztpanel/internal/orgsvc"
	"github.com/antonio-damaso/ztpanel/internal/ratelimit"
	"github.com/antonio-damaso/ztpanel/internal/ztapi"
)

const sessionCookieName = "ztpanel_session"

// loginRateLimit and setupRateLimit bound brute-force attempts against
// the two unauthenticated credential-checking endpoints.
const (
	loginRateLimit  = 10
	setupRateLimit  = 10
	rateLimitWindow = time.Minute
)

type Server struct {
	awg            awg.Controller
	accountMu      sync.Mutex
	networkMu      sync.Mutex
	setupMu        sync.Mutex
	gatewaySocket  string
	gatewayLimiter *ratelimit.Limiter
	zt             *ztapi.Client
	users          *authsvc.UserStore
	sessions       *authsvc.SessionSigner
	orgs           *orgsvc.Store
	audit          *auditsvc.Log
	tokens         *apitoken.Store
	loginLimiter   *ratelimit.Limiter
	setupLimiter   *ratelimit.Limiter
	mux            *http.ServeMux
}

func NewServer(zt *ztapi.Client, users *authsvc.UserStore, sessions *authsvc.SessionSigner, orgs *orgsvc.Store, audit *auditsvc.Log, tokens *apitoken.Store, hub awg.Controller) *Server {
	s := &Server{
		awg: hub, zt: zt, users: users, sessions: sessions, orgs: orgs, audit: audit, tokens: tokens,
		gatewaySocket: os.Getenv("ORBIT_GATEWAY_SOCKET"), gatewayLimiter: ratelimit.New(5, rateLimitWindow),
		loginLimiter: ratelimit.New(loginRateLimit, rateLimitWindow),
		setupLimiter: ratelimit.New(setupRateLimit, rateLimitWindow),
		mux:          http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)

	s.mux.HandleFunc("GET /api/setup/status", s.handleSetupStatus)
	s.mux.HandleFunc("POST /api/setup", rateLimited(s.setupLimiter, s.handleSetup))

	s.mux.HandleFunc("POST /api/login", rateLimited(s.loginLimiter, s.handleLogin))
	s.mux.HandleFunc("POST /api/logout", s.requireAuth(profile, s.handleLogout))
	s.mux.HandleFunc("GET /api/me", s.requireAuth(profile, s.handleMe))
	s.mux.HandleFunc("POST /api/me/password", s.requireAuth(profile, s.handleChangeOwnPassword))

	s.mux.HandleFunc("POST /api/networks/{id}/devices", s.requireAuth(ownerSessionOnly, s.networkWrite(s.handleEnroll)))
	s.mux.HandleFunc("DELETE /api/networks/{id}/devices/{peer}", s.requireAuth(ownerSessionOnly, s.networkWrite(s.handleRevoke)))
	if s.zt != nil {
		s.mux.HandleFunc("GET /api/moons", s.requireAuth(ownerOnly, s.handleMoons))
		s.mux.HandleFunc("GET /api/status", s.requireAuth(ownerOnly, s.handleStatus))
		s.mux.HandleFunc("GET /api/gateway", s.requireAuth(ownerSessionOnly, s.handleGateway))
		s.mux.HandleFunc("POST /api/gateway", s.requireAuth(ownerSessionOnly, s.handleGateway))
	}
	s.mux.HandleFunc("GET /api/activity", s.requireAuth(ownerOnly, s.handleActivity))

	s.mux.HandleFunc("GET /api/subnet-suggestion", s.requireAuth(ownerOnly, s.handleSuggest))
	s.mux.HandleFunc("GET /api/networks", s.requireAuth(personalList, s.handleListNetworks))
	s.mux.HandleFunc("POST /api/networks", s.requireAuth(networkChange, s.networkWrite(s.handleCreateNetwork)))
	s.mux.HandleFunc("GET /api/networks/{id}", s.requireAuth(networkRead, s.handleGetNetwork))
	s.mux.HandleFunc("PATCH /api/networks/{id}", s.requireAuth(networkChange, s.networkWrite(s.handleUpdateNetwork)))
	s.mux.HandleFunc("DELETE /api/networks/{id}", s.requireAuth(networkChange, s.networkWrite(s.handleDeleteNetwork)))

	s.mux.HandleFunc("GET /api/networks/{id}/members", s.requireAuth(networkRead, s.handleListMembers))
	s.mux.HandleFunc("GET /api/networks/{id}/members/{addr}", s.requireAuth(networkRead, s.handleGetMember))
	s.mux.HandleFunc("PATCH /api/networks/{id}/members/{addr}", s.requireAuth(networkChange, s.networkWrite(s.handleUpdateMember)))
	s.mux.HandleFunc("DELETE /api/networks/{id}/members/{addr}", s.requireAuth(networkChange, s.networkWrite(s.handleDeleteMember)))

	s.mux.HandleFunc("GET /api/users", s.requireAuth(ownerSessionOnly, s.handleListUsers))
	s.mux.HandleFunc("POST /api/users", s.requireAuth(ownerSessionOnly, s.handleCreateUser))
	s.mux.HandleFunc("POST /api/users/{name}/password", s.requireAuth(ownerSessionOnly, s.handleSetUserPassword))
	s.mux.HandleFunc("DELETE /api/users/{name}", s.requireAuth(ownerSessionOnly, s.handleDeleteUser))

	s.mux.HandleFunc("GET /api/organizations", s.requireAuth(organizationRead, s.handleListOrganizations))
	s.mux.HandleFunc("POST /api/organizations", s.requireAuth(ownerSessionOnly, s.handleCreateOrganization))
	s.mux.HandleFunc("GET /api/organizations/{orgId}", s.requireAuth(organizationRead, s.handleGetOrganization))
	s.mux.HandleFunc("PATCH /api/organizations/{orgId}", s.requireAuth(ownerSessionOnly, s.handleRenameOrganization))
	s.mux.HandleFunc("DELETE /api/organizations/{orgId}", s.requireAuth(ownerSessionOnly, s.handleDeleteOrganization))
	s.mux.HandleFunc("POST /api/organizations/{orgId}/members", s.requireAuth(ownerSessionOnly, s.handleAddOrgMember))
	s.mux.HandleFunc("DELETE /api/organizations/{orgId}/members/{username}", s.requireAuth(ownerSessionOnly, s.handleRemoveOrgMember))
	s.mux.HandleFunc("GET /api/organizations/{orgId}/networks", s.requireAuth(organizationRead, s.handleListOrgNetworks))
	s.mux.HandleFunc("POST /api/organizations/{orgId}/networks/{nwid}", s.requireAuth(ownerSessionOnly, s.handleAssignNetworkToOrg))
	s.mux.HandleFunc("DELETE /api/organizations/{orgId}/networks/{nwid}", s.requireAuth(ownerSessionOnly, s.handleUnassignNetworkFromOrg))

	s.mux.HandleFunc("GET /api/tokens", s.requireAuth(ownerSessionOnly, s.handleListTokens))
	s.mux.HandleFunc("POST /api/tokens", s.requireAuth(ownerSessionOnly, s.handleCreateToken))
	s.mux.HandleFunc("DELETE /api/tokens/{id}", s.requireAuth(ownerSessionOnly, s.handleRevokeToken))

	s.mux.HandleFunc("POST /mcp", s.requireAuth(mcpAccess, s.handleMCP))
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		if err := json.NewEncoder(w).Encode(v); err != nil {
			log.Printf("writeJSON: %v", err)
		}
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func decodeJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

// Each route declares its own policy. A legacy organization role never grants write access.
type permission uint8

const (
	profile permission = iota + 1 // me, logout, own password
	ownerSessionOnly
	ownerOnly
	organizationRead
	personalList
	networkRead
	networkChange
	mcpAccess
)

type caller struct {
	username                            string
	owner, bearer, readOnly, mustChange bool
}

type callerKey struct{}

func currentCaller(r *http.Request) caller {
	u, _ := r.Context().Value(callerKey{}).(caller)
	return u
}

func userFromContext(r *http.Request) string { return currentCaller(r).username }

func (s *Server) authenticate(r *http.Request) (caller, error) {
	var u caller
	var version string
	if raw, ok := bearerToken(r); ok {
		name, ro, err := s.tokens.Authenticate(raw)
		if err != nil {
			return u, err
		}
		u.username, u.bearer, u.readOnly = name, true, ro
	} else {
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil {
			return u, err
		}
		claims, err := s.sessions.Verify(cookie.Value)
		if err != nil {
			return u, err
		}
		u.username, version = claims.User, claims.Version
	}
	account, err := s.users.Lookup(u.username)
	if err != nil || (!u.bearer && account.SessionVersion != version) ||
		(u.bearer && account.MustChangePassword) {
		return caller{}, authsvc.ErrSessionInvalid
	}
	u.mustChange = account.MustChangePassword
	u.owner = account.Owner && !u.mustChange
	u.readOnly = u.readOnly || !u.owner
	return u, nil
}

func (s *Server) canReadNetwork(u caller, id string) bool {
	if !s.validNetworkID(id) {
		return false
	}
	if u.owner {
		return true
	}
	ok, err := s.orgs.CanViewNetwork(u.username, id)
	return err == nil && ok
}

func (s *Server) allowed(r *http.Request, u caller, p permission) bool {
	if u.mustChange && p != profile {
		return false
	}
	switch p {
	case profile:
		return !u.bearer || r.Method == http.MethodGet || r.Method == http.MethodHead
	case ownerSessionOnly:
		return u.owner && !u.bearer
	case ownerOnly:
		return u.owner
	case personalList, organizationRead, mcpAccess:
		// Personal lists exclude non-owners. Organization and MCP handlers
		// check membership and the requested tool before loading data.
		return true
	case networkRead:
		addr := r.PathValue("addr")
		return (addr == "" || (networkIDPattern.MatchString(r.PathValue("id")) && memberIDPattern.MatchString(addr))) && s.canReadNetwork(u, r.PathValue("id"))
	case networkChange:
		return u.owner && !u.readOnly
	default:
		return false
	}
}

func (s *Server) requireAuth(p permission, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		u, err := s.authenticate(r)
		if err != nil {
			if _, token := bearerToken(r); token {
				w.Header().Set("WWW-Authenticate", "Bearer")
			}
			writeError(w, http.StatusUnauthorized, "not authenticated")
			return
		}
		if !s.allowed(r, u, p) {
			writeError(w, http.StatusForbidden, "access denied")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), callerKey{}, u)))
	}
}

func bearerToken(r *http.Request) (string, bool) {
	auth := r.Header.Get("Authorization")
	if auth == "" {
		return "", false
	}
	scheme, value, ok := strings.Cut(auth, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", true
	}
	return value, true
}

// clientIP returns the request's remote address without its port, for
// use as a rate-limiter key. It does not consult X-Forwarded-For --
// ztpanel is meant to sit directly behind a TLS-terminating reverse
// proxy the deployer controls, not to trust a client-supplied header.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// rateLimited wraps a handler so it returns 429 once its limiter's
// per-IP quota is exhausted, instead of running the handler at all.
func rateLimited(limiter *ratelimit.Limiter, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !limiter.Allow(clientIP(r)) {
			writeError(w, http.StatusTooManyRequests, "too many attempts, try again later")
			return
		}
		next(w, r)
	}
}
