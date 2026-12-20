package video

import (
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"messwerk/internal/kernel"
)

// State of a recording: running → finished or interrupted.
type State string

const (
	Running     State = "running"
	Finished    State = "finished"
	Interrupted State = "interrupted" // the service stopped while it ran
)

// Reason says why a recording ended.
type Reason string

const (
	ByHand   Reason = "by hand"
	StillFor Reason = "still"   // the picture did not change any more
	TooLong  Reason = "longest" // the longest time was over
	DiskFull Reason = "disk"
	Gone     Reason = "gone"   // no picture arrived any more
	Failure  Reason = "failed" // the video could not be written
)

const maxName = 120

// Data is a recording as it is stored and shown.
type Data struct {
	ID        uuid.UUID
	Version   int64
	Name      string
	Source    string // name of the device
	State     State
	Reason    Reason // empty while it runs and if it was interrupted
	StartedAt time.Time
	EndedAt   time.Time // zero while it runs
	Setup     Setup
}

// Recording is the aggregate. Its fields are closed, so a state changes only
// through the methods below.
type Recording struct{ d Data }

// Restore rebuilds a stored recording; only stores call it.
func Restore(d Data) *Recording { return &Recording{d: d} }

// Data returns a copy of the values.
func (r *Recording) Data() Data { return r.d }

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxName {
		return "", kernel.Fail(kernel.Invalid, "the name must have 1 to %d characters", maxName)
	}
	return name, nil
}

// NewRecording starts a recording.
func NewRecording(id uuid.UUID, name, source string, s Setup, now time.Time) (*Recording, error) {
	name, err := cleanName(name)
	if err != nil {
		return nil, err
	}
	return &Recording{Data{ID: id, Version: 1, Name: name, Source: source, State: Running, StartedAt: now, Setup: s}}, nil
}

// End ends the recording.
func (r *Recording) End(why Reason, now time.Time) error { return r.end(Finished, why, now) }

// Interrupt ends a recording whose service stopped.
func (r *Recording) Interrupt(last time.Time) error { return r.end(Interrupted, "", last) }

func (r *Recording) end(s State, why Reason, at time.Time) error {
	if r.d.State != Running {
		return kernel.Fail(kernel.Precondition, "the recording has ended already")
	}
	if at.Before(r.d.StartedAt) {
		at = r.d.StartedAt
	}
	r.d.State, r.d.Reason, r.d.EndedAt = s, why, at
	return nil
}

// Rename changes the name, in every state.
func (r *Recording) Rename(name string) error {
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	r.d.Name = name
	return nil
}

// CheckDelete refuses to delete a recording while it runs.
func (r *Recording) CheckDelete() error {
	if r.d.State == Running {
		return kernel.Fail(kernel.Precondition, "the recording is running; stop it first")
	}
	return nil
}
