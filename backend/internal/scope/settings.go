// Package scope is the oscilloscope. This package is its core: what can be
// set (settings.go), how a capture has to be taken for that (plan.go), what
// is read out of one (signal.go, frame.go), the use cases (service.go) and the
// ports (ports.go). USB, files and protobuf live in the packages below it.
package scope

import (
	"math"
	"slices"
	"time"

	"messwerk/internal/kernel"
)

// The screen has 10 fields across and 8 up.
const (
	Columns = 10
	Rows    = 8
	// Channels of the instrument.
	Channels = 2
)

// VoltsPerDiv can be chosen for a channel, measured at the input.
var VoltsPerDiv = []float64{0.02, 0.05, 0.1, 0.2, 0.5, 1, 2}

// TimesPerDiv can be chosen for the screen.
var TimesPerDiv = []time.Duration{
	100 * time.Nanosecond, 200 * time.Nanosecond, 500 * time.Nanosecond,
	time.Microsecond, 2 * time.Microsecond, 5 * time.Microsecond,
	10 * time.Microsecond, 20 * time.Microsecond, 50 * time.Microsecond,
	100 * time.Microsecond, 200 * time.Microsecond, 500 * time.Microsecond,
	time.Millisecond, 2 * time.Millisecond, 5 * time.Millisecond,
	10 * time.Millisecond, 20 * time.Millisecond, 50 * time.Millisecond,
	100 * time.Millisecond, 200 * time.Millisecond, 500 * time.Millisecond,
	time.Second,
}

// Slope is the edge a trigger waits for.
type Slope string

const (
	Rising  Slope = "rising"
	Falling Slope = "falling"
)

// TriggerMode says what happens without a trigger.
type TriggerMode string

const (
	// Auto shows the signal anyway.
	Auto TriggerMode = "auto"
	// Normal keeps the last picture.
	Normal TriggerMode = "normal"
)

// Channel holds the settings of one input.
type Channel struct {
	On          bool
	VoltsPerDiv float64
	// Probe is the probe's factor.
	Probe int
	// Position is where zero volts lies, in fields above the middle.
	Position float64
	// AC removes the mean by calculation; the instrument cannot do it.
	AC     bool
	Invert bool
}

// Trigger holds when a picture starts.
type Trigger struct {
	// Source is the channel, counted from 0.
	Source int
	Slope  Slope
	Mode   TriggerMode
	// Level is in volts at the probe's tip.
	Level float64
	// Position is where the trigger stands on the screen, 0 is left.
	Position float64
}

// Settings are everything on the front of the instrument.
type Settings struct {
	Channels   [Channels]Channel
	TimePerDiv time.Duration
	Trigger    Trigger
}

// Defaults show channel 1 with ±4 V and the 1 kHz signal of a probe's hook.
func Defaults() Settings {
	return Settings{
		Channels: [Channels]Channel{
			{On: true, VoltsPerDiv: 1, Probe: 1},
			{VoltsPerDiv: 1, Probe: 1},
		},
		TimePerDiv: 500 * time.Microsecond,
		Trigger:    Trigger{Slope: Rising, Mode: Auto, Level: 1, Position: 0.5},
	}
}

func within(v, low, high float64) bool { return v >= low && v <= high } // false for NaN

// Check refuses what the instrument cannot do.
func (s Settings) Check() error {
	fail := func(format string, args ...any) error { return kernel.Fail(kernel.Invalid, format, args...) }
	for i, c := range s.Channels {
		switch {
		case !slices.Contains(VoltsPerDiv, c.VoltsPerDiv):
			return fail("channel %d: %g volts per field is not one of %v", i+1, c.VoltsPerDiv, VoltsPerDiv)
		case c.Probe != 1 && c.Probe != 10 && c.Probe != 100:
			return fail("channel %d: the probe's factor must be 1, 10 or 100", i+1)
		case !within(c.Position, -Rows/2, Rows/2):
			return fail("channel %d: the position must be within %d fields of the middle", i+1, Rows/2)
		}
	}
	t := s.Trigger
	switch {
	case !s.Channels[0].On && !s.Channels[1].On:
		return fail("at least one channel must be on")
	case !slices.Contains(TimesPerDiv, s.TimePerDiv):
		return fail("%v per field is not possible", s.TimePerDiv)
	case t.Source < 0 || t.Source >= Channels:
		return fail("the trigger's channel must be 1 or 2")
	case t.Slope != Rising && t.Slope != Falling:
		return fail("the trigger needs a rising or a falling edge")
	case t.Mode != Auto && t.Mode != Normal:
		return fail("the trigger is automatic or normal")
	case !within(t.Position, 0, 1):
		return fail("the trigger's position must be on the screen")
	case math.IsNaN(t.Level) || math.Abs(t.Level) > 1000:
		return fail("the trigger's level must be within 1000 volts")
	}
	return nil
}

// screen is how much time fits on it.
func (s Settings) screen() time.Duration { return Columns * s.TimePerDiv }
