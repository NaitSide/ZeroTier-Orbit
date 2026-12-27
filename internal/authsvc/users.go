// Package authsvc handles ztpanel's own users (who can log into the
// panel) and sessions. It is deliberately independent from ZeroTier's
// own identity/auth -- this is just "who may operate this UI".
package authsvc

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

var ErrUserExists = errors.New("user already exists")
var ErrUserNotFound = errors.New("user not found")
var ErrInvalidCredentials = errors.New("invalid credentials")

type User struct {
	SessionVersion string `json:"sessionVersion,omitempty"`
	Owner          bool   `json:"owner,omitempty"`
	Name           string `json:"name"`
	PasswordHash   string `json:"passwordHash"`
	// MustChangePassword forces a password reset on next login.
	MustChangePassword bool `json:"mustChangePassword"`
}

// UserStore persists users as a single JSON file. ztpanel's user base
// is expected to be tiny (a handful of admins), so a flat file with a
// mutex is simpler and more auditable than an embedded database.
type UserStore struct {
	path string
	mu   sync.Mutex
}

func NewUserStore(path string) (*UserStore, error) {
	s := &UserStore{path: path}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if err := s.save(map[string]User{}); err != nil {
			return nil, err
		}
	}
	// Legacy installations have no owner field. Never guess among several users.
	users, err := s.load()
	if err != nil {
		return nil, err
	}
	for _, u := range users {
		if u.Owner {
			return s, nil
		}
	}
	for name, u := range users {
		if !u.MustChangePassword && (len(users) == 1 || name == os.Getenv("ORBIT_OWNER")) {
			u.Owner = true
			users[name] = u
			if err := s.save(users); err != nil {
				return nil, err
			}
			break
		}
	}
	return s, nil
}

// Lookup reads the current account for each request, without exposing its password hash.
func (s *UserStore) Lookup(name string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	users, err := s.load()
	if err != nil {
		return User{}, err
	}
	u, ok := users[name]
	if !ok {
		return User{}, ErrUserNotFound
	}
	u.PasswordHash = ""
	return u, nil
}

func (s *UserStore) IsOwner(name string) bool {
	u, err := s.Lookup(name)
	return err == nil && u.Owner && !u.MustChangePassword
}

func (s *UserStore) load() (map[string]User, error) {
	b, err := os.ReadFile(s.path)
	if err != nil {
		return nil, err
	}
	var users map[string]User
	if err := json.Unmarshal(b, &users); err != nil {
		return nil, err
	}
	return users, nil
}

func (s *UserStore) save(users map[string]User) error {
	b, err := json.MarshalIndent(users, "", "  ")
	if err != nil {
		return err
	}
	// Publish the complete file, including on the one-time owner migration.
	temp, err := os.CreateTemp(filepath.Dir(s.path), ".users-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := temp.Write(b); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), s.path)
}

// Count returns how many users exist. Used to decide whether ztpanel
// should bootstrap a first admin account on startup.
func (s *UserStore) Count() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	users, err := s.load()
	if err != nil {
		return 0, err
	}
	return len(users), nil
}

func (s *UserStore) Create(name, password string, mustChangePassword bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	users, err := s.load()
	if err != nil {
		return err
	}
	if _, exists := users[name]; exists {
		return ErrUserExists
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	users[name] = User{SessionVersion: rand.Text(), Name: name, Owner: len(users) == 0 && !mustChangePassword, PasswordHash: hash, MustChangePassword: mustChangePassword}
	return s.save(users)
}

func (s *UserStore) List() ([]User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	users, err := s.load()
	if err != nil {
		return nil, err
	}
	out := make([]User, 0, len(users))
	for _, u := range users {
		u.PasswordHash = "" // never leak hashes to callers
		u.SessionVersion = ""
		out = append(out, u)
	}
	return out, nil
}

func (s *UserStore) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	users, err := s.load()
	if err != nil {
		return err
	}
	if _, exists := users[name]; !exists {
		return ErrUserNotFound
	}
	delete(users, name)
	return s.save(users)
}

func (s *UserStore) SetPassword(name, password string, mustChangePassword bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	users, err := s.load()
	if err != nil {
		return err
	}
	u, exists := users[name]
	if !exists {
		return ErrUserNotFound
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	u.PasswordHash = hash
	u.SessionVersion = rand.Text()
	u.MustChangePassword = mustChangePassword
	users[name] = u
	return s.save(users)
}

// Authenticate checks a username/password pair and returns the user
// on success. It does not distinguish "no such user" from "wrong
// password" in the returned error, to avoid leaking which usernames
// exist -- and, for the same reason, always runs a bcrypt comparison
// even when the user doesn't exist, so a missing user doesn't return
// measurably faster than a wrong password and let a timing side
// channel do the same job.
func (s *UserStore) Authenticate(name, password string) (User, error) {
	s.mu.Lock()
	users, err := s.load()
	s.mu.Unlock()
	if err != nil {
		return User{}, err
	}
	u, exists := users[name]
	hash := u.PasswordHash
	if !exists {
		hash = dummyPasswordHash
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil || !exists {
		return User{}, ErrInvalidCredentials
	}
	u.PasswordHash = ""
	return u, nil
}

// dummyPasswordHash is a valid bcrypt hash of an unused, unguessable
// value -- compared against on every lookup of a nonexistent user,
// purely so that path costs the same bcrypt work as a real one.
const dummyPasswordHash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"

func hashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
