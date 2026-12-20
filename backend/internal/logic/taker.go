package logic

import "encoding/binary"

// taker turns the stream of samples into a capture and looks for the trigger.
type taker struct {
	set    Settings
	want   int // samples in all
	before int // of them before the trigger

	pos     int // samples seen since reset
	last    uint16
	start   int // the first sample that may be kept
	trigger int // -1 until it was found
	changes []seen
}

// seen is a change with its place in the stream, which may be endless.
type seen struct {
	at     int
	levels uint16
}

func newTaker(s Settings) *taker {
	t := &taker{set: s, want: s.samples()}
	if s.Trigger.Edge != None {
		t.before = int(float64(t.want) * s.Before)
	}
	t.reset()
	return t
}

func (t *taker) reset() {
	t.pos, t.start, t.trigger, t.changes = 0, 0, -1, t.changes[:0]
	if t.set.Trigger.Edge == None {
		t.trigger = 0
	}
}

// end is the sample after the last one that is wanted.
func (t *taker) end() int { return t.trigger + t.want - t.before }

func (t *taker) done() bool { return t.trigger >= 0 && t.pos >= t.end() }

// add takes a piece and returns false when it needs no more.
func (t *taker) add(b []byte) bool {
	step := 1
	if t.set.Wide() {
		step = 2
	}
	for i := 0; i+step <= len(b) && !t.done(); {
		v := uint16(b[i])
		if step == 2 {
			v |= uint16(b[i+1]) << 8
		}
		v &= t.set.Channels
		if v != t.last || t.pos == 0 {
			t.change(v)
		}
		i += step
		t.pos++
		// Most of the time nothing changes: look at eight bytes at once.
		if i >= step && i+8 <= len(b) {
			same := pattern(b[i-step:i], step)
			for i+8 <= len(b) && binary.LittleEndian.Uint64(b[i:]) == same && !t.near(8/step) {
				i += 8
				t.pos += 8 / step
			}
		}
	}
	t.forget()
	return !t.done()
}

// pattern is eight bytes full of one sample.
func pattern(sample []byte, step int) uint64 {
	if step == 2 {
		return uint64(binary.LittleEndian.Uint16(sample)) * 0x0001_0001_0001_0001
	}
	return uint64(sample[0]) * 0x0101_0101_0101_0101
}

// near says that the end lies within the next samples.
func (t *taker) near(n int) bool { return t.trigger >= 0 && t.pos+n > t.end() }

func (t *taker) change(v uint16) {
	if t.trigger < 0 && t.pos > 0 {
		bit := uint16(1) << t.set.Trigger.Channel
		rose, fell := v&bit != 0 && t.last&bit == 0, v&bit == 0 && t.last&bit != 0
		if e := t.set.Trigger.Edge; rose && e != Falling || fell && e != Rising {
			t.trigger = t.pos
			t.start = max(0, t.pos-t.before)
		}
	}
	t.changes = append(t.changes, seen{t.pos, v})
	t.last = v
}

// forget drops what lies too far before a trigger that did not come yet.
func (t *taker) forget() {
	if t.trigger >= 0 {
		return
	}
	old := 0
	for old+1 < len(t.changes) && t.changes[old+1].at <= t.pos-t.before {
		old++
	}
	if old > len(t.changes)/2 {
		t.changes = t.changes[:copy(t.changes, t.changes[old:])]
	}
}

// capture returns what was taken, or nil if there is nothing to show.
func (t *taker) capture() *Capture {
	end := min(t.pos, t.end())
	if t.trigger < 0 || end <= t.start {
		return nil
	}
	c := &Capture{Settings: t.set, Samples: end - t.start}
	if t.set.Trigger.Edge != None {
		at := t.trigger - t.start
		c.Trigger = &at
	}
	for _, x := range t.changes {
		at := uint32(max(x.at-t.start, 0))
		if n := len(c.changes); n > 0 && at == 0 {
			c.changes[0].levels = x.levels
		} else if x.at < end {
			c.changes = append(c.changes, change{at, x.levels})
		}
	}
	return c
}
