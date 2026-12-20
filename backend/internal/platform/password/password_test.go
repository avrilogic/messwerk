package password

import "testing"

func TestHashAndVerify(t *testing.T) {
	s := New()
	hash := s.HashPassword("correct horse battery")
	if hash == s.HashPassword("correct horse battery") {
		t.Error("two hashes of one password must differ")
	}
	if !s.VerifyPassword(hash, "correct horse battery") || s.VerifyPassword(hash, "wrong") {
		t.Error("only the right password passes")
	}
	for _, broken := range []string{"", "x", "$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHRzYWx0c2FsdA$", "$argon2id$v=19$m=a$b$c$d"} {
		if s.VerifyPassword(broken, "") {
			t.Errorf("%q must not pass", broken)
		}
	}
}
