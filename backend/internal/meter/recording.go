package meter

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
	Running State = "running"
	// Finished: somebody stopped it.
	Finished State = "finished"
	// Interrupted: the service stopped while it ran.
	Interrupted State = "interrupted"
)

const maxName = 120

// Data is a recording as it is stored and shown, without its points.
type Data struct {
	ID       uuid.UUID
	Version  int64
	Name     string
	Function Function
	State    State
	// Interval is the time between two points; 0: every reading.
	Interval  time.Duration
	StartedAt time.Time
	// EndedAt is zero while it runs.
	EndedAt time.Time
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

// NewRecording starts a recording of one function.
func NewRecording(id uuid.UUID, name string, f Function, interval time.Duration, now time.Time) (*Recording, error) {
	name, err := cleanName(name)
	if err != nil {
		return nil, err
	}
	return &Recording{Data{ID: id, Version: 1, Name: name, Function: f, State: Running, Interval: interval, StartedAt: now}}, nil
}

// Takes reports whether a reading belongs into the recording.
func (r *Recording) Takes(v Reading) bool {
	return r.d.State == Running && v.Function == r.d.Function && !v.At.Before(r.d.StartedAt)
}

// Stop ends the recording.
func (r *Recording) Stop(now time.Time) error { return r.end(Finished, now) }

// Interrupt ends a recording whose service stopped, at its last point.
func (r *Recording) Interrupt(last time.Time) error { return r.end(Interrupted, last) }

func (r *Recording) end(s State, at time.Time) error {
	if r.d.State != Running {
		return kernel.Fail(kernel.Precondition, "the recording has ended already")
	}
	if at.Before(r.d.StartedAt) {
		at = r.d.StartedAt
	}
	r.d.State, r.d.EndedAt = s, at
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
