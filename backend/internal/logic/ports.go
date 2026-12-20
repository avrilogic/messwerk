package logic

import (
	"context"
	"errors"
)

// Status says whether the logic analyzer can be used.
type Status struct {
	Ready bool
	// Problem says why not.
	Problem string
}

// Plan says how to sample.
type Plan struct {
	// Rate in samples per second.
	Rate int
	// Wide has two bytes per sample, channels 0 to 7 first.
	Wide bool
	// Samples are enough; 0 for as many as it takes.
	Samples int
}

// ErrOverrun ends a stream whose samples did not get to the computer fast
// enough. What came before has no gap.
var ErrOverrun = errors.New("the connection to the logic analyzer is too slow for this speed")

// Device is the logic analyzer.
type Device interface {
	// Run stays connected until ctx ends and reports every change.
	Run(ctx context.Context, status func(Status))
	// Stream samples without a gap and hands over piece after piece, until
	// piece returns false, ctx ends or something fails. A piece is only valid
	// during the call.
	Stream(ctx context.Context, p Plan, piece func([]byte) bool) error
}
