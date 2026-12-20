package logic

import (
	"slices"
	"time"

	"messwerk/internal/kernel"
)

// Rates can be chosen, in samples per second.
var Rates = []int{
	20e3, 25e3, 50e3, 100e3, 200e3, 250e3, 500e3, 1e6, 2e6, 3e6, 4e6, 6e6, 8e6, 12e6, 16e6, 24e6,
}

const (
	// maxWideRate counts as soon as one of the channels 8 to 15 is used:
	// then every sample has two bytes.
	maxWideRate = 12e6
	// MaxSamples is what fits into one capture.
	MaxSamples = 16_000_000
	minSamples = 100
)

// Edge is what a trigger waits for.
type Edge string

const (
	None    Edge = ""
	Rising  Edge = "rising"
	Falling Edge = "falling"
	Either  Edge = "either"
)

// Trigger holds when a capture starts. Without an edge it starts at once.
type Trigger struct {
	Edge    Edge
	Channel int
}

// Settings say what to record.
type Settings struct {
	// Channels has a bit for every channel to record.
	Channels uint16
	Rate     int
	Length   time.Duration
	Trigger  Trigger
	// Before is the share of the capture that lies before the trigger.
	Before float64
}

// Defaults record a second of the first eight channels.
func Defaults() Settings {
	return Settings{Channels: 0xff, Rate: 4e6, Length: time.Second, Before: 0.1}
}

// Wide says whether every sample has two bytes.
func (s Settings) Wide() bool { return s.Channels > 0xff }

// samples of the whole capture.
func (s Settings) samples() int { return int(s.Length.Seconds() * float64(s.Rate)) }

// Check refuses what cannot be recorded.
func (s Settings) Check() error {
	switch {
	case s.Channels == 0:
		return kernel.Fail(kernel.Invalid, "choose at least one channel")
	case !slices.Contains(Rates, s.Rate):
		return kernel.Fail(kernel.Invalid, "the instrument cannot take %d samples per second", s.Rate)
	case s.Wide() && s.Rate > maxWideRate:
		return kernel.Fail(kernel.Invalid, "with one of the channels 8 to 15 it goes up to 12 MS/s")
	case s.Length < 0 || s.Length > 24*time.Hour || s.samples() > MaxSamples:
		return kernel.Fail(kernel.Invalid, "that is too long; at this speed up to %v fit", time.Duration(float64(MaxSamples)/float64(s.Rate)*float64(time.Second)).Round(time.Millisecond))
	case s.samples() < minSamples:
		return kernel.Fail(kernel.Invalid, "that is too short; take at least %d samples", minSamples)
	case !slices.Contains([]Edge{None, Rising, Falling, Either}, s.Trigger.Edge):
		return kernel.Fail(kernel.Invalid, "the trigger waits for a rising or a falling edge, or for either")
	case s.Trigger.Edge != None && (s.Trigger.Channel < 0 || s.Trigger.Channel >= Channels || s.Channels>>s.Trigger.Channel&1 == 0):
		return kernel.Fail(kernel.Invalid, "the trigger needs one of the recorded channels")
	case !(s.Before >= 0 && s.Before <= 0.9):
		return kernel.Fail(kernel.Invalid, "up to 90 %% of the capture can lie before the trigger")
	}
	return nil
}
