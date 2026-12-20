package access_test

import (
	"path/filepath"
	"testing"
	"time"

	"messwerk/internal/access"
	"messwerk/internal/access/file"
	"messwerk/internal/kernel"
	"messwerk/internal/platform/password"
)

func bench(t *testing.T) (*access.Service, *time.Time) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	s := &access.Service{Store: file.Store(filepath.Join(t.TempDir(), "access.json")), Secrets: password.New()}
	s.Now = func() time.Time { return now }
	return s, &now
}

func of(t *testing.T, s *access.Service, token string) access.Access {
	t.Helper()
	a, err := s.Of(token)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestWithoutAPasswordEverybodyOperates(t *testing.T) {
	s, _ := bench(t)
	if a := of(t, s, ""); a.PasswordSet || !a.MayOperate {
		t.Errorf("%+v", a)
	}
	if _, err := s.SignIn("anything", "here"); !kernel.Is(err, kernel.Precondition) {
		t.Errorf("sign in without a password: %v", err)
	}
}

func TestPassword(t *testing.T) {
	s, now := bench(t)
	if _, err := s.SetPassword("short"); !kernel.Is(err, kernel.Invalid) {
		t.Errorf("a short password: %v", err)
	}
	first, err := s.SetPassword("first password")
	if err != nil {
		t.Fatal(err)
	}
	if a := of(t, s, first); !a.PasswordSet || !a.MayOperate {
		t.Errorf("whoever set it goes on: %+v", a)
	}
	if err := s.Check(""); !kernel.Is(err, kernel.Unauthenticated) {
		t.Errorf("everybody else only watches: %v", err)
	}
	if _, err := s.SignIn("another one", "here"); !kernel.Is(err, kernel.Invalid) {
		t.Errorf("a wrong password: %v", err)
	}
	second, err := s.SignIn("first password", "here")
	if err != nil || !of(t, s, second).MayOperate || !of(t, s, first).MayOperate {
		t.Errorf("two browsers: %v", err)
	}
	if err := s.SignOut(first); err != nil || of(t, s, first).MayOperate || !of(t, s, second).MayOperate {
		t.Errorf("sign out ends one session: %v", err)
	}

	// A change ends every session but the caller's.
	third, err := s.SetPassword("second password")
	if err != nil || of(t, s, second).MayOperate || !of(t, s, third).MayOperate {
		t.Errorf("change: %v", err)
	}
	*now = now.Add(access.SessionLength)
	if of(t, s, third).MayOperate {
		t.Error("a session must end")
	}
	if _, err := s.SetPassword(""); err != nil || !of(t, s, "").MayOperate || of(t, s, "").PasswordSet {
		t.Errorf("removing: %v", err)
	}
}

func TestGuessing(t *testing.T) {
	s, now := bench(t)
	if _, err := s.SetPassword("first password"); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		if _, err := s.SignIn("a guess at it", "far"); !kernel.Is(err, kernel.Invalid) {
			t.Fatal(err)
		}
	}
	if _, err := s.SignIn("first password", "far"); !kernel.Is(err, kernel.Exhausted) {
		t.Errorf("after ten wrong ones: %v", err)
	}
	if _, err := s.SignIn("first password", "here"); err != nil {
		t.Errorf("another address: %v", err)
	}
	*now = now.Add(15 * time.Minute)
	if _, err := s.SignIn("first password", "far"); err != nil {
		t.Errorf("after the pause: %v", err)
	}
}
