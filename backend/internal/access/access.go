// Package access decides who may operate the bench. Everybody may watch.
// Without a password everybody may also operate; with one, whoever entered
// it on this browser. There are no accounts. This package is the core; files
// and protobuf live in the packages below it.
package access

import (
	"bytes"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	"messwerk/internal/kernel"
)

const (
	// MinPassword is the shortest password.
	MinPassword = 8
	maxPassword = 200
	// SessionLength is how long a browser may operate before it is asked
	// again.
	SessionLength = 30 * 24 * time.Hour
	// maxSessions is far more than a household has browsers.
	maxSessions = 100
)

// State is what is remembered. Without a password it is empty.
type State struct {
	PasswordHash string
	Sessions     []Session
}

// Session is a browser on which the password was entered. Only the hash of
// its token is kept.
type Session struct {
	TokenHash []byte
	ExpiresAt time.Time
}

// Store keeps the state.
type Store interface {
	Load() (State, error)
	Save(State) error
}

// Secrets is the part that needs cryptography.
type Secrets interface {
	HashPassword(password string) string
	VerifyPassword(hash, password string) bool
	NewToken() string
	HashToken(token string) []byte
}

// Service holds the use cases. It reads the state on every call, so the
// command line can change it while the service runs.
type Service struct {
	Store   Store
	Secrets Secrets
	Now     kernel.Clock

	mu       sync.Mutex // around load and save
	throttle Throttle
}

// Access is what one browser may do.
type Access struct {
	PasswordSet bool
	MayOperate  bool
}

// Of returns what the browser with this session token may do.
func (s *Service) Of(token string) (Access, error) {
	st, err := s.Store.Load()
	if err != nil {
		return Access{}, err
	}
	if st.PasswordHash == "" {
		return Access{MayOperate: true}, nil
	}
	a := Access{PasswordSet: true}
	if token != "" {
		hash, now := s.Secrets.HashToken(token), s.Now()
		a.MayOperate = slices.ContainsFunc(st.Sessions, func(x Session) bool {
			return bytes.Equal(x.TokenHash, hash) && now.Before(x.ExpiresAt)
		})
	}
	return a, nil
}

// Check refuses a browser that may only watch.
func (s *Service) Check(token string) error {
	a, err := s.Of(token)
	if err == nil && !a.MayOperate {
		return kernel.Fail(kernel.Unauthenticated, "enter the password to operate the bench")
	}
	return err
}

// verify compares the password with the one that is set. client is the
// caller's network address, for the throttle.
func (s *Service) verify(st State, password, client string) error {
	if s.throttle.Blocked(client, s.Now()) {
		return kernel.Fail(kernel.Exhausted, "too many wrong passwords; try again in a few minutes")
	}
	if len(password) > 4*maxPassword || !s.Secrets.VerifyPassword(st.PasswordHash, password) {
		s.throttle.Failed(client, s.Now())
		return kernel.Fail(kernel.Invalid, "the password is wrong")
	}
	s.throttle.Succeeded(client)
	return nil
}

// CheckPassword is for programs, which send the password with every request
// and have no session.
func (s *Service) CheckPassword(password, client string) error {
	st, err := s.Store.Load()
	if err != nil || st.PasswordHash == "" {
		return err
	}
	if password == "" {
		return kernel.Fail(kernel.Unauthenticated, "operating the bench needs its password; send it as Authorization: Bearer <password>")
	}
	return s.verify(st, password, client)
}

// SignIn checks the password and returns the token of a new session.
func (s *Service) SignIn(password, client string) (string, error) {
	st, err := s.Store.Load()
	if err != nil {
		return "", err
	}
	if st.PasswordHash == "" {
		return "", kernel.Fail(kernel.Precondition, "there is no password; everybody may operate the bench")
	}
	if err := s.verify(st, password, client); err != nil {
		return "", err
	}
	return s.begin(func(now State) (State, error) {
		if now.PasswordHash != st.PasswordHash {
			return now, kernel.Fail(kernel.Conflict, "the password was changed in the meantime; try again")
		}
		return now, nil
	})
}

// SignOut ends the session.
func (s *Service) SignOut(token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.Store.Load()
	if err != nil {
		return err
	}
	hash := s.Secrets.HashToken(token)
	st.Sessions = slices.DeleteFunc(st.Sessions, func(x Session) bool { return bytes.Equal(x.TokenHash, hash) })
	return s.Store.Save(st)
}

// SetPassword sets, changes or, if it is empty, removes the password. Every
// session ends; the caller gets the token of a new one, if one is needed.
func (s *Service) SetPassword(password string) (string, error) {
	if password == "" {
		s.mu.Lock()
		defer s.mu.Unlock()
		return "", s.Store.Save(State{})
	}
	if n := utf8.RuneCountInString(password); n < MinPassword || n > maxPassword {
		return "", kernel.Fail(kernel.Invalid, "the password must have %d to %d characters", MinPassword, maxPassword)
	}
	hash := s.Secrets.HashPassword(password)
	return s.begin(func(State) (State, error) { return State{PasswordHash: hash}, nil })
}

// begin adds a session to the state that change returns.
func (s *Service) begin(change func(State) (State, error)) (string, error) {
	token, now := s.Secrets.NewToken(), s.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.Store.Load()
	if err != nil {
		return "", err
	}
	if st, err = change(st); err != nil {
		return "", err
	}
	st.Sessions = slices.DeleteFunc(st.Sessions, func(x Session) bool { return !now.Before(x.ExpiresAt) })
	if over := len(st.Sessions) - maxSessions + 1; over > 0 {
		st.Sessions = st.Sessions[over:]
	}
	st.Sessions = append(st.Sessions, Session{TokenHash: s.Secrets.HashToken(token), ExpiresAt: now.Add(SessionLength)})
	return token, s.Store.Save(st)
}
