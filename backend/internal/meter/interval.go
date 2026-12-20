package meter

import (
	"time"

	"messwerk/internal/kernel"
)

// Intervals are what the pages offer: how often a reading goes into the curve
// and into a recording. 0 takes every reading, about two a second. The meter
// itself has no such setting and always measures at its own pace. Eight of them
// fill two rows on a phone; others can be set through the contract.
var Intervals = []time.Duration{
	0, time.Second, 5 * time.Second, 10 * time.Second, 30 * time.Second, time.Minute, 10 * time.Minute, time.Hour,
}

const maxInterval = 24 * time.Hour

func checkInterval(d time.Duration) error {
	if d < 0 || d > maxInterval || d%time.Second != 0 {
		return kernel.Fail(kernel.Invalid, "the interval must be 0 (every reading) to %d seconds", int(maxInterval.Seconds()))
	}
	return nil
}

// early is how much sooner than asked for a reading may come: half the time
// between two of them. So the nearest one counts, and the points keep to the
// clock instead of falling behind a little each time.
const early = 250 * time.Millisecond

// pace picks one reading per interval.
type pace struct {
	every time.Duration
	// next is when the next one is due; zero: at once.
	next time.Time
}

func (p *pace) takes(at time.Time) bool {
	// A wait longer than the interval means that the clock was set back.
	if wait := p.next.Sub(at); wait > early && wait <= p.every+early {
		return false
	}
	p.next = p.next.Add(p.every)
	if d := p.next.Sub(at); d <= 0 || d > p.every+early {
		p.next = at.Add(p.every) // the first one, or after a break
	}
	return true
}

// restart lets the next reading count.
func (p *pace) restart() { p.next = time.Time{} }
