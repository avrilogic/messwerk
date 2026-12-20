// Package demo simulates the logic analyzer: a display and a memory on I²C, a
// serial line and an SPI memory, again every 20 ms.
package demo

import (
	"context"
	"sort"
	"time"

	"messwerk/internal/logic"
)

// The channels and what is on them.
const (
	scl = iota
	sda
	tx
	cs
	clk
	mosi
	miso
	square
)

const period = 20 * time.Millisecond

// Analyzer implements logic.Device.
type Analyzer struct{ changes []change }

// change is a time within the period with the levels from then on.
type change struct {
	at     time.Duration
	levels uint16
}

// pen draws the lines one after the other.
type pen struct {
	at   time.Duration
	list [8][]time.Duration // where a line changes, from high level on
	high [8]bool
}

func (p *pen) set(ch int, high bool) {
	if p.high[ch] != high {
		p.high[ch] = high
		p.list[ch] = append(p.list[ch], p.at)
	}
}

// New returns a simulated logic analyzer.
func New() *Analyzer {
	p := &pen{}
	for ch := range p.high {
		p.high[ch] = true
	}

	p.at = time.Millisecond
	p.serial(tx, 115200, "messwerk: 3.284 V\r\n")

	p.at = 5 * time.Millisecond
	p.i2c(true, 0x78, 0x00, 0xaf)
	p.at += 50 * time.Microsecond
	p.i2c(false, 0xa0, 0x10)
	p.i2c(true, append([]byte{0xa1}, "messwerk"...)...)
	p.at += 100 * time.Microsecond
	p.i2c(true, 0x42) // nobody there

	p.at = 8 * time.Millisecond
	p.spi([]byte{0x9f, 0, 0, 0}, []byte{0xff, 0xef, 0x40, 0x18})
	p.at += 40 * time.Microsecond
	p.spi([]byte{0x03, 0, 0, 0, 0, 0, 0, 0}, append([]byte{0xff, 0xff, 0xff, 0xff}, "boot"...))

	for p.at = 0; p.at < period; p.at += 500 * time.Microsecond {
		p.set(square, p.at/(500*time.Microsecond)%2 == 0)
	}

	// Put the lines together.
	levels := map[time.Duration]uint16{0: 0}
	for ch := range p.list {
		for _, at := range p.list[ch] {
			levels[at] |= 1 << ch
		}
	}
	a := &Analyzer{}
	for at := range levels {
		a.changes = append(a.changes, change{at: at})
	}
	sort.Slice(a.changes, func(i, j int) bool { return a.changes[i].at < a.changes[j].at })
	now := uint16(0xff)
	for i, c := range a.changes {
		now ^= levels[c.at]
		a.changes[i].levels = now
	}
	return a
}

func (p *pen) serial(ch, baud int, text string) {
	bit := time.Second / time.Duration(baud)
	for _, b := range []byte(text) {
		p.set(ch, false)
		p.at += bit
		for n := range 8 {
			p.set(ch, b>>n&1 == 1)
			p.at += bit
		}
		p.set(ch, true)
		p.at += bit
	}
}

// i2c sends bytes at 100 kHz. Address 0x21 has nobody who answers, and the
// last byte of a read is refused, as it should be.
func (p *pen) i2c(stop bool, bytes ...byte) {
	const quarter = 2500 * time.Nanosecond
	step := func(ch int, high bool) {
		p.set(ch, high)
		p.at += quarter
	}
	step(sda, true)
	step(scl, true)
	step(sda, false)
	step(scl, false)
	for i, b := range bytes {
		refused := b == 0x42 && i == 0 || bytes[0]&1 == 1 && i == len(bytes)-1
		for n := 8; n >= 0; n-- {
			high := refused
			if n > 0 {
				high = b>>(n-1)&1 == 1
			}
			step(sda, high)
			step(scl, true)
			p.at += quarter
			step(scl, false)
		}
	}
	if stop {
		step(sda, false)
		step(scl, true)
		step(sda, true)
	}
}

func (p *pen) spi(out, in []byte) {
	const half = 500 * time.Nanosecond
	p.set(cs, false)
	p.set(clk, false)
	p.at += 2 * half
	for i := range out {
		for n := 7; n >= 0; n-- {
			p.set(mosi, out[i]>>n&1 == 1)
			p.set(miso, in[i]>>n&1 == 1)
			p.at += half
			p.set(clk, true)
			p.at += half
			p.set(clk, false)
		}
		p.at += 2 * half
	}
	p.set(cs, true)
	p.at += half
}

// Run implements logic.Device.
func (a *Analyzer) Run(ctx context.Context, status func(logic.Status)) {
	status(logic.Status{Ready: true})
	<-ctx.Done()
}

// Stream implements logic.Device. It is as fast as the real one.
func (a *Analyzer) Stream(ctx context.Context, p logic.Plan, piece func([]byte) bool) error {
	const each = 20 * time.Millisecond
	size := max(p.Rate/50, 1)
	tick := time.NewTicker(each)
	defer tick.Stop()
	var b []byte
	for n := 0; ; {
		b = b[:0]
		i := 0
		for range size {
			at := time.Duration(int64(n) * int64(time.Second) / int64(p.Rate))
			n++
			at %= period
			for i > 0 && a.changes[i].at > at {
				i = 0
			}
			for i+1 < len(a.changes) && a.changes[i+1].at <= at {
				i++
			}
			b = append(b, byte(a.changes[i].levels))
			if p.Wide {
				b = append(b, 0)
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
		if !piece(b) {
			return nil
		}
	}
}
