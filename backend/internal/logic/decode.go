package logic

import (
	"time"

	"messwerk/internal/kernel"
)

// Word is one value on a line.
type Word struct {
	// Start and End are samples.
	Start, End int
	Value      uint32
	// Refused: nobody acknowledged it (I²C).
	Refused bool
	// Problem says in plain words what is wrong with it.
	Problem string
}

// Message is what belongs together: what a UART sends without a pause, an I²C
// transfer, what SPI sends under one select.
type Message struct {
	Start, End int
	// Words of the line; SPI has a second one.
	Words [2][]Word
	// Repeated: an I²C transfer that began without a stop before it.
	Repeated bool
	// Open: the capture ended before the message did.
	Open bool
}

// Decoder reads a protocol out of a capture.
type Decoder interface {
	// Decode returns the messages and what it found out on the way.
	Decode(c *Capture) ([]Message, Found, error)
}

// Found is what a decoder had to find out by itself.
type Found struct {
	// Baud is the speed of a UART.
	Baud float64
}

// glitch turns a time into samples.
func (c *Capture) glitch(d time.Duration) (int, error) {
	if d < 0 || d > time.Second {
		return 0, kernel.Fail(kernel.Invalid, "pulses up to a second long can be left out")
	}
	return int(d.Seconds()*float64(c.Settings.Rate) + 0.5), nil
}
