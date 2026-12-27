package authsvc

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

var ErrSessionInvalid = errors.New("invalid or expired session")

const sessionTTL = 7 * 24 * time.Hour

type sessionClaims struct {
	User    string `json:"user"`
	Version string `json:"v,omitempty"`
	Expires int64  `json:"exp"`
}

// SessionSigner signs stateless cookies. A password change or a new account
// with the same name invalidates the previous account's session version.
type SessionSigner struct {
	key []byte
}

func NewSessionSigner(keyPath string) (*SessionSigner, error) {
	key, err := loadOrCreateKey(keyPath)
	if err != nil {
		return nil, err
	}
	return &SessionSigner{key: key}, nil
}

func loadOrCreateKey(path string) ([]byte, error) {
	if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
		return b, nil
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("generating session key: %w", err)
	}
	if err := os.WriteFile(path, key, 0o600); err != nil {
		return nil, fmt.Errorf("persisting session key: %w", err)
	}
	return key, nil
}

func (s *SessionSigner) Issue(user User) (string, time.Time) {
	expires := time.Now().Add(sessionTTL)
	claims := sessionClaims{User: user.Name, Version: user.SessionVersion, Expires: expires.Unix()}
	payload, _ := json.Marshal(claims)

	payloadB64 := base64.RawURLEncoding.EncodeToString(payload)
	sig := s.sign(payloadB64)
	return payloadB64 + "." + sig, expires
}

func (s *SessionSigner) Verify(token string) (sessionClaims, error) {
	parts := strings.SplitN(token, ".", 2)
	if len(parts) != 2 {
		return sessionClaims{}, ErrSessionInvalid
	}
	payloadB64, sig := parts[0], parts[1]

	if !hmac.Equal([]byte(sig), []byte(s.sign(payloadB64))) {
		return sessionClaims{}, ErrSessionInvalid
	}

	payload, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return sessionClaims{}, ErrSessionInvalid
	}
	var claims sessionClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return sessionClaims{}, ErrSessionInvalid
	}
	if time.Now().Unix() > claims.Expires {
		return sessionClaims{}, ErrSessionInvalid
	}
	return claims, nil
}

func (s *SessionSigner) sign(data string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(data))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
