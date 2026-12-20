package video

import (
	"time"

	"messwerk/internal/kernel"
)

const (
	// minFree is left on the disk for everything else on the machine.
	minFree = 500 << 20
	// goneAfter ends a recording without any picture. Shorter gaps happen
	// when a USB connection is made anew.
	goneAfter = time.Minute
)

// Rule says when a recording ends by itself. Zero times mean never.
type Rule struct {
	// Still is how long the picture may stay the same.
	Still   time.Duration
	Changes Changes
	Longest time.Duration
}

func (r Rule) check() error {
	if r.Still != 0 && (r.Still < 5*time.Second || r.Still > time.Hour) {
		return kernel.Fail(kernel.Invalid, "the time of a still picture must be 5 seconds to 1 hour")
	}
	if r.Longest != 0 && (r.Longest < time.Minute || r.Longest > 24*time.Hour) {
		return kernel.Fail(kernel.Invalid, "the longest time must be 1 minute to 24 hours")
	}
	if _, ok := thresholds[r.Changes]; !ok {
		return kernel.Fail(kernel.Invalid, "unknown choice of what counts as a change")
	}
	return nil
}

// progress is what a running recording is judged by.
type progress struct {
	ran, still, without time.Duration // without any picture
	free                int64
}

// over returns why the recording ends now, or nothing.
func (r Rule) over(p progress) Reason {
	switch {
	case p.free < minFree:
		return DiskFull
	case r.Longest > 0 && p.ran >= r.Longest:
		return TooLong
	case r.Still > 0 && min(p.still, p.ran) >= r.Still:
		return StillFor
	case min(p.without, p.ran) >= goneAfter:
		return Gone
	}
	return ""
}
