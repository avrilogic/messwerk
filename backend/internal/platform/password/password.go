// Package password implements access.Secrets with argon2id and the system's
// randomness.
package password

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// The minimum OWASP recommends for argon2id: 19 MiB, 2 passes, 1 thread.
const (
	memory  = 19 * 1024
	passes  = 2
	threads = 1
	keyLen  = 32
)

// Secrets implements access.Secrets.
type Secrets struct{ slots chan struct{} }

// New returns Secrets that hash at most four passwords at a time, so a burst
// of sign-ins cannot use up the memory.
func New() Secrets { return Secrets{slots: make(chan struct{}, 4)} }

var b64 = base64.RawStdEncoding

func (s Secrets) key(password, salt []byte, m, t uint32, p uint8, n uint32) []byte {
	s.slots <- struct{}{}
	defer func() { <-s.slots }()
	return argon2.IDKey(password, salt, t, m, p, n)
}

// HashPassword returns the argon2id hash in PHC string format.
func (s Secrets) HashPassword(password string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt) // never fails
	key := s.key([]byte(password), salt, memory, passes, threads, keyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memory, passes, threads,
		b64.EncodeToString(salt), b64.EncodeToString(key))
}

// VerifyPassword checks a password with the parameters stored in the hash.
func (s Secrets) VerifyPassword(hash, password string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false
	}
	return subtle.ConstantTimeCompare(s.key([]byte(password), salt, m, t, p, uint32(len(want))), want) == 1
}

// NewToken returns a random session token.
func (Secrets) NewToken() string { return rand.Text() }

// HashToken returns what the store keeps of a token. The token is random, so
// a fast hash is enough.
func (Secrets) HashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}
