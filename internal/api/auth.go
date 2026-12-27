package api

import (
	"net/http"
	"time"

	"github.com/antonio-damaso/ztpanel/internal/authsvc"
)

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	user, err := s.users.Authenticate(req.Username, req.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}

	s.issueSessionCookie(w, r, user)
	writeJSON(w, http.StatusOK, map[string]any{
		"username": user.Name, "role": panelRole(user.Owner && !user.MustChangePassword), "version": orbitVersion, "engines": s.engines(),
		"mustChangePassword": user.MustChangePassword,
	})
}

// issueSessionCookie is shared by handleLogin and handleSetup -- both
// end with the caller holding a valid session.
func (s *Server) issueSessionCookie(w http.ResponseWriter, r *http.Request, user authsvc.User) {
	token, expires := s.sessions.Issue(user)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   isRequestSecure(r),
		SameSite: http.SameSiteLaxMode,
		Expires:  expires,
	})
}

// isRequestSecure reports whether the original client request arrived
// over HTTPS, either directly (r.TLS) or, since ztpanel is normally
// deployed behind a TLS-terminating reverse proxy that forwards plain
// HTTP, via the proxy's own X-Forwarded-Proto header. A forged header
// can only make the cookie Secure when it shouldn't be -- browsers
// refuse to accept a Secure cookie from a response not itself served
// over HTTPS -- never the other way around.
func isRequestSecure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return r.Header.Get("X-Forwarded-Proto") == "https"
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Expires:  time.Unix(0, 0),
	})
	writeJSON(w, http.StatusOK, nil)
}

func panelRole(owner bool) string {
	if owner {
		return "owner"
	}
	return "user"
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u := currentCaller(r)
	body := map[string]any{"username": u.username, "role": panelRole(u.owner), "version": orbitVersion, "engines": s.engines()}
	if u.mustChange {
		body["mustChangePassword"] = true
	}
	writeJSON(w, http.StatusOK, body)
}

type changePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

func (s *Server) handleChangeOwnPassword(w http.ResponseWriter, r *http.Request) {
	if _, token := bearerToken(r); token {
		writeError(w, 403, "session required")
		return
	}
	var req changePasswordRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	s.accountMu.Lock()
	defer s.accountMu.Unlock()
	username := userFromContext(r)

	if _, err := s.users.Authenticate(username, req.CurrentPassword); err != nil {
		writeError(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}
	if len(req.NewPassword) < 8 {
		writeError(w, http.StatusBadRequest, "new password must be at least 8 characters")
		return
	}
	if err := s.users.SetPassword(username, req.NewPassword, false); err != nil {
		writeError(w, http.StatusInternalServerError, "could not update password")
		return
	}
	user, err := s.users.Lookup(username)
	if err != nil {
		writeError(w, 500, "could not load account")
		return
	}
	s.issueSessionCookie(w, r, user)
	writeJSON(w, http.StatusOK, nil)
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.users.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list users")
		return
	}
	writeJSON(w, http.StatusOK, users)
}

type createUserRequest struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" || len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "name is required and password must be at least 8 characters")
		return
	}
	s.accountMu.Lock()
	defer s.accountMu.Unlock()
	// Older installations may still have bindings for a deleted username.
	if _, err := s.users.Lookup(req.Name); err == authsvc.ErrUserNotFound {
		if err := s.clearUserAccess(req.Name); err != nil {
			writeError(w, 500, "could not clear previous account access")
			return
		}
	} else if err != nil {
		writeError(w, 500, "could not read account")
		return
	}
	err := s.users.Create(req.Name, req.Password, true)
	if err == authsvc.ErrUserExists {
		writeError(w, http.StatusConflict, "a user with that name already exists")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create user")
		return
	}
	s.audit.Record(userFromContext(r), "created panel user", req.Name, "")
	writeJSON(w, http.StatusCreated, nil)
}

type setPasswordRequest struct {
	Password           string `json:"password"`
	MustChangePassword bool   `json:"mustChangePassword"`
}

func (s *Server) handleSetUserPassword(w http.ResponseWriter, r *http.Request) {
	if !s.ownerSession(r) {
		writeError(w, 403, "owner session required")
		return
	}
	name := r.PathValue("name")
	if r.PathValue("name") == userFromContext(r) {
		writeError(w, 403, "use your profile to change your own password")
		return
	}
	var req setPasswordRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}
	s.accountMu.Lock()
	defer s.accountMu.Unlock()
	if _, err := s.users.Lookup(name); err != nil {
		writeError(w, 404, "user not found")
		return
	}
	if err := s.tokens.RevokeAll(name); err != nil {
		writeError(w, 500, "could not revoke tokens")
		return
	}
	if err := s.users.SetPassword(name, req.Password, req.MustChangePassword); err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	s.audit.Record(userFromContext(r), "reset password", name, "")
	writeJSON(w, http.StatusOK, nil)
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	if !s.ownerSession(r) {
		writeError(w, 403, "owner session required")
		return
	}
	name := r.PathValue("name")
	if name == userFromContext(r) {
		writeError(w, http.StatusBadRequest, "you may not delete your own account")
		return
	}
	s.accountMu.Lock()
	defer s.accountMu.Unlock()
	if _, err := s.users.Lookup(name); err != nil {
		writeError(w, 404, "user not found")
		return
	}
	if err := s.clearUserAccess(name); err != nil {
		writeError(w, 500, "could not remove account access")
		return
	}
	if err := s.users.Delete(name); err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	s.audit.Record(userFromContext(r), "deleted panel user", name, "")
	writeJSON(w, http.StatusOK, nil)
}

func (s *Server) clearUserAccess(username string) error {
	if err := s.tokens.RevokeAll(username); err != nil {
		return err
	}
	return s.orgs.RemoveUser(username)
}
