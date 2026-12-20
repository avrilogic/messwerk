package video

import (
	"context"
	"time"
	"uuid"
)

// Plugged is what is plugged in.
type Plugged struct {
	Sources []Source
	Cards   []Card
}

// Devices finds and opens cameras and grabbers.
type Devices interface {
	// Run reports what is plugged in, at once and after every change, until
	// ctx ends.
	Run(ctx context.Context, plugged func(Plugged))
	Open(id string) (Device, error)
}

// Device is an open device. Only Set may be called while Stream runs.
type Device interface {
	// Apply sets the device up, as near to m as it can.
	Apply(m Mode) error
	// State is what the device is set to and what it can do.
	State() (Mode, Options, error)
	// Set changes a control and returns all of them, because one can depend
	// on another.
	Set(control uint32, value int64) ([]Control, error)
	// Stream hands over frames until ctx ends or something fails.
	Stream(ctx context.Context, frame func(Frame)) error
	Close() error
}

// Microphone records from sound cards.
type Microphone interface {
	// Listen hands over pieces of sound until ctx ends or something fails.
	Listen(ctx context.Context, card string, sound func(Sound)) error
}

// Take is what a recorder needs to know beforehand.
type Take struct {
	File  string
	Setup Setup
	// Start is the time the video begins.
	Start time.Time
}

// Recorder writes videos.
type Recorder interface {
	Start(t Take) (Tape, error)
}

// Tape is a video that is being written. Frame and Sound never wait: what
// does not fit is left out.
type Tape interface {
	Frame(Frame)
	Sound(Sound)
	// Lost is how many frames were left out.
	Lost() int
	// Failed is closed when writing has ended by itself.
	Failed() <-chan struct{}
	// Close ends the video and waits until the file is complete.
	Close() error
}

// Store keeps recordings and the settings of the devices.
type Store interface {
	Insert(r *Recording) error
	Get(id uuid.UUID) (*Recording, error)
	// Save writes r if the stored version is still the one r was read with,
	// and returns it with its new version; otherwise kernel.Conflict.
	Save(r *Recording) (*Recording, error)
	// Delete removes r and its video under the same condition.
	Delete(r *Recording) error
	// List returns the recordings before one (or all), newest first.
	List(before uuid.UUID, limit int) ([]Summary, error)
	// Size is how large the video is at present.
	Size(id uuid.UUID) int64
	// Unfinished returns what still counts as running, with the time its
	// video was last written. Asked once, when the service starts.
	Unfinished() ([]Unfinished, error)
	// File is where the video is.
	File(id uuid.UUID) string
	// Free is how many bytes there is room for.
	Free() (int64, error)

	Configs() (map[string]Config, error)
	SaveConfigs(map[string]Config) error
}

// Unfinished is a recording nobody ended.
type Unfinished struct {
	Recording *Recording
	Last      time.Time
}

// Summary is one row of the list.
type Summary struct {
	Data
	Size int64
}
