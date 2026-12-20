package meter

import (
	"context"
	"time"
	"uuid"
)

// Status says whether the meter can be used.
type Status struct {
	Ready bool
	// Problem says why not.
	Problem string
}

// Device is the multimeter.
type Device interface {
	// Run stays connected until ctx ends. It reports every change of the
	// connection and every new reading, one after the other.
	Run(ctx context.Context, status func(Status), reading func(Reading))
	// Select switches and returns once the meter shows it. An empty range
	// lets the meter choose.
	Select(ctx context.Context, f Function, rang string) error
	// Relative counts from the present value on, or from zero again.
	Relative(ctx context.Context, on bool) error
}

// Store keeps recordings.
type Store interface {
	// Insert adds a running recording; kernel.Precondition if one is running.
	Insert(r *Recording) error
	Get(id uuid.UUID) (*Recording, error)
	// Save writes r if the stored version is still the one r was read with,
	// and returns it with its new version; otherwise kernel.Conflict.
	Save(r *Recording) (*Recording, error)
	// Delete removes r and its points under the same condition.
	Delete(r *Recording) error
	// List returns the recordings before one (or all), newest first.
	List(before uuid.UUID, limit int) ([]Summary, error)
	// Points returns the curve in order.
	Points(id uuid.UUID) ([]Point, error)

	// Append adds a point to the running recording.
	Append(id uuid.UUID, p Point) error
	// Unfinished returns what still counts as running, with the time of its
	// last point (or its start). Asked once, when the service starts.
	Unfinished() ([]Unfinished, error)
}

// Settings keeps what somebody has set, beyond a restart.
type Settings interface {
	// Interval returns zero if there is none yet.
	Interval() (time.Duration, error)
	SaveInterval(d time.Duration) error
}

// Unfinished is a recording nobody ended.
type Unfinished struct {
	Recording *Recording
	Last      time.Time
}

// Summary is one row of the list.
type Summary struct {
	Data
	Points int64
}
