// Package logic is the logic analyzer. This package is its core: what can be
// set (settings.go), what was recorded (capture.go), how it gets recorded
// (taker.go, service.go), what it means (uart.go, i2c.go, spi.go) and the
// ports (ports.go). USB and protobuf live in the packages below it.
package logic

import (
	"cmp"
	"slices"
	"time"

	"messwerk/internal/kernel"
)

// Channels of the instrument.
const Channels = 16

// change is a sample at which at least one channel changed, with the levels
// from there on, channel 0 in the lowest bit.
type change struct {
	at     uint32
	levels uint16
}

// Capture is what was recorded. It never changes.
type Capture struct {
	// Number counts the captures of this run of the service.
	Number   int
	At       time.Time
	Settings Settings
	Samples  int
	// Trigger is the sample with the trigger; nil without one.
	Trigger *int
	// Cut means that the connection could not keep up, so the end is missing.
	Cut bool

	changes []change // the first one is sample 0
}

// Seconds returns when a sample was taken, seen from the trigger or else
// from the start.
func (c *Capture) Seconds(sample int) float64 {
	if c.Trigger != nil {
		sample -= *c.Trigger
	}
	return float64(sample) / float64(c.Settings.Rate)
}

// Sample is the other way round. It stays within the capture.
func (c *Capture) Sample(seconds float64) int {
	s := seconds * float64(c.Settings.Rate)
	if c.Trigger != nil {
		s += float64(*c.Trigger)
	}
	return int(min(max(s, 0), float64(c.Samples)))
}

// Wave is one channel: its level at the start and where it changes.
type Wave struct {
	First bool
	Edges []int
}

// Wave returns a channel. Pulses shorter than glitch samples are left out.
func (c *Capture) Wave(channel, glitch int) (Wave, error) {
	if channel < 0 || channel >= Channels {
		return Wave{}, kernel.Fail(kernel.Invalid, "the channels go from 0 to %d", Channels-1)
	}
	if c.Settings.Channels>>channel&1 == 0 {
		return Wave{}, kernel.Fail(kernel.Precondition, "channel %d was not recorded", channel)
	}
	var w Wave
	level := false
	for i, x := range c.changes {
		now := x.levels>>channel&1 == 1
		switch {
		case i == 0:
			w.First, level = now, now
		case now == level:
		default:
			level = now
			if n := len(w.Edges); n > 0 && int(x.at)-w.Edges[n-1] < glitch {
				w.Edges = w.Edges[:n-1] // it went back at once
				continue
			}
			w.Edges = append(w.Edges, int(x.at))
		}
	}
	return w, nil
}

// Level returns the level at a sample.
func (w Wave) Level(sample int) bool {
	i, _ := slices.BinarySearch(w.Edges, sample+1)
	return w.First != (i%2 == 1)
}

// next returns the index of the first edge at or after a sample.
func (w Wave) next(sample int) int {
	i, _ := slices.BinarySearch(w.Edges, sample)
	return i
}

// after returns the level after edge i.
func (w Wave) after(i int) bool { return w.First != (i%2 == 0) }

// Activity sums up a channel.
type Activity struct {
	Channel int
	First   bool
	Edges   int
	// Shortest is the shortest pulse between two edges in samples, 0 without.
	Shortest int
	// High is the share of the time at high level.
	High float64
	// Period is the usual time between two rising edges in samples, 0 without.
	Period int
}

// Activity sums up every recorded channel.
func (c *Capture) Activity() []Activity {
	var list []Activity
	for ch := range Channels {
		w, err := c.Wave(ch, 0)
		if err != nil {
			continue
		}
		a := Activity{Channel: ch, First: w.First, Edges: len(w.Edges)}
		high, from := 0, 0
		var rising, periods []int
		for i, e := range w.Edges {
			if i > 0 && (a.Shortest == 0 || e-from < a.Shortest) {
				a.Shortest = e - from
			}
			if w.after(i) {
				rising = append(rising, e)
			} else {
				high += e - from
			}
			from = e
		}
		if w.Level(c.Samples - 1) {
			high += c.Samples - from
		}
		a.High = float64(high) / float64(max(c.Samples, 1))
		for i := 1; i < len(rising); i++ {
			periods = append(periods, rising[i]-rising[i-1])
		}
		if len(periods) > 0 {
			slices.Sort(periods)
			a.Period = periods[len(periods)/2]
		}
		list = append(list, a)
	}
	return list
}

// Column is what a narrow strip of the picture shows: the channels that were
// low in it, and those that were high.
type Column struct{ Low, High uint16 }

// Columns draws a part of the capture with so many strips.
func (c *Capture) Columns(from, to, count int) ([]Column, error) {
	if from < 0 || to > c.Samples || from >= to || count < 1 || count > 4096 {
		return nil, kernel.Fail(kernel.Invalid, "this part of the capture does not exist")
	}
	i, found := slices.BinarySearchFunc(c.changes, from, func(x change, at int) int { return cmp.Compare(int(x.at), at) })
	if !found {
		i--
	}
	list := make([]Column, count)
	for n := range list {
		end := from + (to-from)*(n+1)/count
		l := c.changes[i].levels
		col := Column{Low: ^l, High: l}
		for i+1 < len(c.changes) && int(c.changes[i+1].at) < end {
			i++
			col.Low |= ^c.changes[i].levels
			col.High |= c.changes[i].levels
		}
		col.Low &= c.Settings.Channels
		col.High &= c.Settings.Channels
		list[n] = col
		// A change right at the border belongs to the next strip.
		if i+1 < len(c.changes) && int(c.changes[i+1].at) == end && end < to {
			i++
		}
	}
	return list, nil
}
