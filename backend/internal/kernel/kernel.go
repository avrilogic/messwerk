// Package kernel holds the few words every module shares: errors with a
// kind, the clock and the source of ids. It knows the
// standard library only.
package kernel

import (
	"errors"
	"fmt"
	"time"
	"uuid"
)

// Kind says what went wrong in terms of the domain. The rpc edge turns it
// into a Connect code (platform/rpcx), nobody else does.
type Kind int

const (
	// Invalid: the input breaks a rule on its own.
	Invalid Kind = iota + 1
	// NotFound: there is no such thing.
	NotFound
	// Unauthenticated: the password is missing.
	Unauthenticated
	// Precondition: the state does not allow it.
	Precondition
	// Conflict: somebody changed it since the caller read it.
	Conflict
	// Exhausted: a limit is reached for now.
	Exhausted
)

// Error is a refusal with a text for the caller. Any other error is a fault:
// it is logged and the caller learns nothing about it.
type Error struct {
	Kind Kind
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

// Fail builds a refusal. The text says what is wrong and what to do.
func Fail(kind Kind, format string, args ...any) error {
	return &Error{Kind: kind, Msg: fmt.Sprintf(format, args...)}
}

// Is reports whether err is a refusal of this kind.
func Is(err error, kind Kind) bool {
	var e *Error
	return errors.As(err, &e) && e.Kind == kind
}

// Clock returns the current time. The core never calls time.Now itself.
type Clock func() time.Time

// IDs returns a new id. The ids ascend with time (UUIDv7), so sorting by id
// sorts by creation.
type IDs func() uuid.UUID
