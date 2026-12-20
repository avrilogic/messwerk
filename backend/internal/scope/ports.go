package scope

import "context"

// Status says whether the oscilloscope can be used.
type Status struct {
	Ready bool
	// Problem says why not.
	Problem string
}

// Device is the oscilloscope.
type Device interface {
	// Run stays connected until ctx ends and reports every change.
	Run(ctx context.Context, status func(Status))
	// Capture takes one block without a gap. After an error the device
	// connects anew and says so through status.
	Capture(ctx context.Context, p Plan) (Samples, error)
	// Roll samples without an end and hands over piece after piece, until ctx
	// ends or something fails.
	Roll(ctx context.Context, p Plan, piece func(Samples)) error
}

// Store remembers the offsets of the inputs.
type Store interface {
	Zeros() (Zeros, error)
	SaveZeros(Zeros) error
}
