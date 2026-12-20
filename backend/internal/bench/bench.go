// Package bench sums up what all instruments do.
package bench

import "time"

// Glance is what one look at the bench shows. Two of them can be compared.
type Glance struct {
	Scope Scope
	Logic Logic
	Meter Meter
	Video Video
	// Free is how many bytes are left for recordings.
	Free int64
}

// Scope is the oscilloscope.
type Scope struct{ Ready, Running bool }

// Logic is the logic analyzer. Captured: there is something to look at.
type Logic struct{ Ready, Waiting, Taking, Captured bool }

// Meter is the multimeter with its display. Since is zero while nothing is
// recorded.
type Meter struct {
	Ready      bool
	Text, Unit string
	Since      time.Time
}

// Video are the video devices. Since is when the first running recording
// began, or zero.
type Video struct {
	Devices int
	Since   time.Time
}
