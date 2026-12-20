package logic

import (
	"time"

	"messwerk/internal/kernel"
)

// I2C decodes the bus of the same name. The first word of a message is the
// address with the direction in its lowest bit, as it is on the line.
type I2C struct {
	Clock, Data int
	Glitch      time.Duration
}

// Decode implements Decoder.
func (b I2C) Decode(c *Capture) ([]Message, Found, error) {
	if b.Clock == b.Data {
		return nil, Found{}, kernel.Fail(kernel.Invalid, "clock and data need a channel each")
	}
	glitch, err := c.glitch(b.Glitch)
	if err != nil {
		return nil, Found{}, err
	}
	clock, err := c.Wave(b.Clock, glitch)
	if err != nil {
		return nil, Found{}, err
	}
	data, err := c.Wave(b.Data, glitch)
	if err != nil {
		return nil, Found{}, err
	}

	var (
		list    []Message
		running bool
		word    Word
		bits    int
	)
	finish := func(at int, open bool) {
		m := &list[len(list)-1]
		m.End, m.Open = at, open
		// The clock of a stop or of a new start is no bit of a word.
		if bits > 1 {
			word.End, word.Problem = at, "incomplete"
			m.Words[0] = append(m.Words[0], word)
		}
		running, bits = false, 0
	}
	scl, sda := clock.First, data.First
	for i, j := 0, 0; i < len(clock.Edges) || j < len(data.Edges); {
		at := c.Samples
		if i < len(clock.Edges) {
			at = clock.Edges[i]
		}
		if j < len(data.Edges) {
			at = min(at, data.Edges[j])
		}
		was := scl
		turned := false
		if i < len(clock.Edges) && clock.Edges[i] == at {
			scl = !scl
			i++
		}
		if j < len(data.Edges) && data.Edges[j] == at {
			sda, turned = !sda, true
			j++
		}
		switch {
		case was && scl && turned && !sda: // start
			again := running
			if running {
				finish(at, false)
			}
			list = append(list, Message{Start: at, Repeated: again})
			running = true
		case was && scl && turned && sda: // stop
			if running {
				finish(at, false)
			}
		case !was && scl && running: // a bit
			if bits == 0 {
				word = Word{Start: at}
			}
			if bits < 8 {
				word.Value <<= 1
				if sda {
					word.Value |= 1
				}
				bits++
				continue
			}
			word.End, word.Refused = at, sda
			m := &list[len(list)-1]
			m.Words[0] = append(m.Words[0], word)
			bits = 0
		}
	}
	if running {
		finish(c.Samples, true)
	}
	return list, Found{}, nil
}
