package logic

import (
	"slices"
	"time"

	"messwerk/internal/kernel"
)

// SPI decodes a clocked bus with up to two data lines.
type SPI struct {
	Clock int
	// Out and In are the data lines from and to the controller, MOSI and
	// MISO; nil for a line that is not connected. Their words are the first
	// and the second of a message.
	Out, In *int
	// Select is the line that chooses the device; nil without one. Then a
	// pause of the clock ends a message.
	Select *int
	// SelectHigh: the device is chosen at high level.
	SelectHigh bool
	// Mode is 0 to 3.
	Mode int
	// Bits of a word, 1 to 32.
	Bits     int
	LSBFirst bool
	Glitch   time.Duration
}

// Decode implements Decoder.
func (b SPI) Decode(c *Capture) ([]Message, Found, error) {
	switch {
	case b.Mode < 0 || b.Mode > 3:
		return nil, Found{}, kernel.Fail(kernel.Invalid, "the mode is 0, 1, 2 or 3")
	case b.Bits < 1 || b.Bits > 32:
		return nil, Found{}, kernel.Fail(kernel.Invalid, "a word has 1 to 32 bits")
	case b.Out == nil && b.In == nil:
		return nil, Found{}, kernel.Fail(kernel.Invalid, "choose at least one data line")
	}
	glitch, err := c.glitch(b.Glitch)
	if err != nil {
		return nil, Found{}, err
	}
	clock, err := c.Wave(b.Clock, glitch)
	if err != nil {
		return nil, Found{}, err
	}
	var data [2]*Wave
	for i, ch := range []*int{b.Out, b.In} {
		if ch != nil {
			w, err := c.Wave(*ch, glitch)
			if err != nil {
				return nil, Found{}, err
			}
			data[i] = &w
		}
	}

	// Modes 0 and 3 read at the rising edge, 1 and 2 at the falling one.
	rising := b.Mode == 0 || b.Mode == 3
	var reads []int
	for i, e := range clock.Edges {
		if clock.after(i) == rising {
			reads = append(reads, e)
		}
	}
	parts, err := b.parts(c, reads, glitch)
	if err != nil {
		return nil, Found{}, err
	}

	var list []Message
	for _, p := range parts {
		m := Message{Start: p.start, End: p.end, Open: p.open}
		for bits := range slices.Chunk(p.reads, b.Bits) {
			for line, w := range data {
				if w == nil {
					continue
				}
				x := Word{Start: bits[0], End: bits[len(bits)-1] + 1}
				for n, at := range bits {
					// The level just before the edge: many devices change
					// the line right after it.
					if !w.Level(max(at-1, 0)) {
						continue
					}
					if b.LSBFirst {
						x.Value |= 1 << n
					} else {
						x.Value |= 1 << (len(bits) - 1 - n)
					}
				}
				if len(bits) < b.Bits {
					x.Problem = "incomplete"
				}
				m.Words[line] = append(m.Words[line], x)
			}
		}
		list = append(list, m)
	}
	return list, Found{}, nil
}

// part is the stretch of a message with the samples at which to read.
type part struct {
	start, end int
	open       bool
	reads      []int
}

func (b SPI) parts(c *Capture, reads []int, glitch int) ([]part, error) {
	var list []part
	if b.Select == nil {
		if len(reads) < 2 {
			return nil, nil
		}
		steps := make([]int, 0, len(reads))
		for i := 1; i < len(reads); i++ {
			steps = append(steps, reads[i]-reads[i-1])
		}
		slices.Sort(steps)
		// Between two words of a message there is often a short pause.
		pause := 16 * steps[len(steps)/2]
		from := 0
		for i := 1; i <= len(reads); i++ {
			if i == len(reads) || reads[i]-reads[i-1] > pause {
				list = append(list, part{start: reads[from], end: reads[i-1] + 1, reads: reads[from:i]})
				from = i
			}
		}
		return list, nil
	}
	sel, err := c.Wave(*b.Select, glitch)
	if err != nil {
		return nil, err
	}
	chosen := func(high bool) bool { return high == b.SelectHigh }
	add := func(start, end int, open bool) {
		i, _ := slices.BinarySearch(reads, start)
		j, _ := slices.BinarySearch(reads, end)
		if i < j {
			list = append(list, part{start, end, open, reads[i:j]})
		}
	}
	start, on := 0, chosen(sel.First)
	for i, e := range sel.Edges {
		if now := chosen(sel.after(i)); now {
			start, on = e, true
		} else if on {
			add(start, e, false)
			on = false
		}
	}
	if on {
		add(start, c.Samples, true)
	}
	return list, nil
}
