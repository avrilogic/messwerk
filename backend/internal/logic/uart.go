package logic

import (
	"math"
	"slices"
	"time"

	"messwerk/internal/kernel"
)

// Parity of a UART.
type Parity string

const (
	NoParity Parity = "none"
	Even     Parity = "even"
	Odd      Parity = "odd"
)

// UART decodes one direction of a serial line.
type UART struct {
	Channel int
	// Baud is the speed; 0 finds it out.
	Baud float64
	// Bits of data, 5 to 9.
	Bits   int
	Parity Parity
	// Invert is for lines that rest at low level, such as RS-232.
	Invert bool
	Glitch time.Duration
}

// bauds are what people use. A speed that is measured close to one of them is
// that one.
var bauds = []float64{
	300, 600, 1200, 2400, 4800, 9600, 14400, 19200, 28800, 31250, 38400, 57600, 74880, 115200, 125000, 230400, 250000,
	460800, 500000, 576000, 921600, 1e6, 1.5e6, 2e6, 3e6, 4e6,
}

// Decode implements Decoder.
func (u UART) Decode(c *Capture) ([]Message, Found, error) {
	switch {
	case u.Bits < 5 || u.Bits > 9:
		return nil, Found{}, kernel.Fail(kernel.Invalid, "a character has 5 to 9 bits")
	case !slices.Contains([]Parity{NoParity, Even, Odd}, u.Parity):
		return nil, Found{}, kernel.Fail(kernel.Invalid, "the parity is none, even or odd")
	case !(u.Baud >= 0 && u.Baud <= 1e8):
		return nil, Found{}, kernel.Fail(kernel.Invalid, "this is no speed")
	}
	glitch, err := c.glitch(u.Glitch)
	if err != nil {
		return nil, Found{}, err
	}
	w, err := c.Wave(u.Channel, glitch)
	if err != nil {
		return nil, Found{}, err
	}
	if u.Invert {
		w.First = !w.First
	}
	rate := float64(c.Settings.Rate)
	baud := u.Baud
	var words []Word
	if baud == 0 {
		bit := w.bit()
		if bit == 0 {
			return nil, Found{}, kernel.Fail(kernel.Precondition, "there is too little on channel %d to find out the speed", u.Channel)
		}
		// The shortest pulse may have been two or three bits long.
		worst := math.Inf(1)
		for n := 1.0; n <= 3; n++ {
			try := near(rate * n / bit)
			list := u.words(w, rate/try, c.Samples)
			if bad := wrong(list); bad < worst-0.1 {
				worst, baud, words = bad, try, list
			}
		}
	} else if rate/baud < 2.5 {
		return nil, Found{}, kernel.Fail(kernel.Precondition, "the capture is too coarse for this speed; take at least four samples per bit")
	} else {
		words = u.words(w, rate/baud, c.Samples)
	}
	return together(words, 3*float64(u.Bits+2)*rate/baud), Found{Baud: baud}, nil
}

// wrong is the share of words that do not fit.
func wrong(list []Word) float64 {
	if len(list) == 0 {
		return 1
	}
	bad := 0
	for _, w := range list {
		if w.Problem != "" {
			bad++
		}
	}
	return float64(bad) / float64(len(list))
}

// near returns the usual speed close by, or else the measured one.
func near(baud float64) float64 {
	for _, b := range bauds {
		if math.Abs(baud/b-1) < 0.035 {
			return b
		}
	}
	return math.Round(baud)
}

// bit returns how long the shortest usual pulse is, in samples, or 0.
func (w Wave) bit() float64 {
	if len(w.Edges) < 6 {
		return 0
	}
	widths := make([]int, 0, len(w.Edges))
	for i := 1; i < len(w.Edges); i++ {
		widths = append(widths, w.Edges[i]-w.Edges[i-1])
	}
	slices.Sort(widths)
	// A few shorter ones may be noise.
	shortest := float64(widths[len(widths)/50])
	sum, n := 0.0, 0.0
	for _, x := range widths {
		if f := float64(x); f >= shortest*0.6 && f <= shortest*1.4+1 {
			sum, n = sum+f, n+1
		}
	}
	bit := sum / n
	// Longer pulses are several bits and tell it more exactly.
	sum, n = 0, 0
	for _, x := range widths {
		k := math.Round(float64(x) / bit)
		if k >= 1 && k <= 10 && math.Abs(float64(x)/bit-k) < 0.25 {
			sum, n = sum+float64(x), n+k
		}
	}
	return sum / n
}

// words finds every character. A line at rest is high.
func (u UART) words(w Wave, bit float64, samples int) []Word {
	var list []Word
	parity := 0
	if u.Parity != NoParity {
		parity = 1
	}
	stop := float64(1+u.Bits+parity) + 0.5 // the middle of the stop bit
	for at := 0; ; {
		i := w.next(at)
		for i < len(w.Edges) && w.after(i) {
			i++
		}
		if i >= len(w.Edges) {
			return list
		}
		start := w.Edges[i]
		level := func(bits float64) bool { return w.Level(start + int(bits*bit)) }
		if float64(start)+stop*bit >= float64(samples) {
			return list // the capture ends within it
		}
		if level(0.5) {
			at = start + 1 // too short for a start bit
			continue
		}
		x := Word{Start: start, End: start + int((stop+0.5)*bit)}
		ones := 0
		for n := range u.Bits {
			if level(1.5 + float64(n)) {
				x.Value |= 1 << n
				ones++
			}
		}
		if parity == 1 {
			if level(1.5 + float64(u.Bits)) {
				ones++
			}
			if (ones%2 == 1) != (u.Parity == Odd) {
				x.Problem = "wrong parity"
			}
		}
		at = start + int(stop*bit)
		if !level(stop) {
			x.Problem = "no stop bit"
			if x.Value == 0 {
				x.Problem = "break"
			}
			// Go on when the line is at rest again.
			for i = w.next(at); i < len(w.Edges) && !w.after(i); i++ {
			}
			if i < len(w.Edges) {
				at = w.Edges[i]
			} else {
				at = samples
			}
		}
		list = append(list, x)
	}
}

// together puts words without a longer pause between them into a message.
func together(words []Word, pause float64) []Message {
	var list []Message
	for _, x := range words {
		if n := len(list); n == 0 || float64(x.Start-list[n-1].End) > pause {
			list = append(list, Message{Start: x.Start})
		}
		m := &list[len(list)-1]
		m.Words[0] = append(m.Words[0], x)
		m.End = x.End
	}
	return list
}
