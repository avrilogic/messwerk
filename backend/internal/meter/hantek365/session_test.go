package hantek365

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"messwerk/internal/kernel"
	"messwerk/internal/meter"
)

// chip behaves like the real meter did when every code was tried on it.
type chip struct {
	t        *testing.T
	function meter.Function
	at       int // range, as a place in meter.Modes
	auto     bool
	relative bool
	next     time.Time // when the next reading is ready
	stale    int       // readings with old digits after a change
	answer   []byte
	deaf     bool
	presses  int
	loses    int // ignores the press with this number
}

func (c *chip) ranges() []string {
	for _, m := range meter.Modes {
		if m.Function == c.function {
			return m.Ranges
		}
	}
	return nil
}

func (c *chip) press(code byte) {
	if c.presses++; c.loses > 0 && c.presses == c.loses {
		return
	}
	c.stale = 2
	if code == codeRelative {
		c.relative = !c.relative
		c.auto = !c.relative && c.ranges() != nil
		return
	}
	for f, base := range codes {
		if base == code {
			c.function, c.relative, c.auto, c.at = f, false, true, 0
			if f == meter.Ohm {
				c.at = 4 // open leads
			}
			return
		}
	}
	switch {
	case c.auto && code&0x0f == 1 && c.function != meter.Ohm:
		c.at = 0
	case c.ranges() != nil:
		c.at = (c.at + 1) % len(c.ranges())
	}
	c.auto = false
}

func (c *chip) packet() []byte {
	b := []byte("\xa0+0123 4\x00\x00\x00\x00\x00\r\n")
	if c.stale > 0 {
		c.stale--
		b[2] = '9' // digits from before
	}
	if c.auto {
		b[8] |= flagAuto
	}
	if c.relative {
		b[8] |= flagRelative
	}
	switch c.function {
	case meter.VoltDC, meter.VoltAC:
		b[11] = flagVolt
		b[7] = "421420"[c.at]
		if c.at < 2 {
			b[7] = "24"[c.at]
			b[10] = flagMilli
		}
		if c.at >= 2 {
			b[7] = "1240"[c.at-2]
		}
		if c.function == meter.VoltAC {
			b[8] |= flagAC
		}
	case meter.Ohm:
		b[11] = flagOhm
		b[7] = "412412"[c.at]
		b[10] = []byte{0, flagKilo, flagKilo, flagKilo, flagMega, flagMega}[c.at]
	case meter.Temperature:
		b[11] = flagCelsius
	}
	return b
}

func (c *chip) Bulk(endpoint uint8, data []byte, _ time.Duration) (int, error) {
	time.Sleep(2 * time.Millisecond)
	if c.deaf {
		return 0, errors.New("unplugged")
	}
	if endpoint == epOut {
		if data[0] == 0x03 {
			c.press(data[1])
			c.answer = []byte{accepted}
			return len(data), nil
		}
		c.answer = []byte{0xaa}
		if now := time.Now(); now.After(c.next) {
			c.next = now.Add(500 * time.Millisecond)
			c.answer = c.packet()
		}
		return len(data), nil
	}
	return copy(data, c.answer), nil
}

func TestChoose(t *testing.T) {
	for _, loses := range []int{0, 4, 11} {
		choose(t, loses)
	}
}

func choose(t *testing.T, loses int) {
	for _, m := range []meter.Mode{meter.Modes[0], meter.Modes[1], meter.Modes[6], meter.Modes[10]} {
		for _, rang := range append([]string{""}, m.Ranges...) {
			synctest.Test(t, func(t *testing.T) {
				c := &chip{t: t, function: meter.VoltDC, auto: true, loses: loses}
				var shown []meter.Reading
				s := &session{dev: c, report: func(r meter.Reading) { shown = append(shown, r) }}
				if _, err := s.until(2*time.Second, func(meter.Reading) bool { return false }); err != nil {
					t.Fatal(err)
				}
				shown = nil
				began := time.Now()
				if err := s.choose(m.Function, rang); err != nil {
					t.Fatalf("%s %q: %v", m.Function, rang, err)
				}
				if len(shown) != 1 || shown[0].Function != m.Function || rang != "" && shown[0].Range != rang || shown[0].AutoRange != (rang == "") {
					t.Errorf("%s %q: the first readings afterwards are %+v", m.Function, rang, shown)
				}
				for _, r := range shown {
					if r.Text[0] == '9' {
						t.Errorf("%s %q: digits from before the change got through", m.Function, rang)
					}
				}
				if d := time.Since(began); d > 12*time.Second {
					t.Errorf("%s %q took %v", m.Function, rang, d)
				}
			})
		}
	}
}

func TestRelative(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := &chip{t: t, function: meter.VoltDC, auto: true}
		s := &session{dev: c, report: func(meter.Reading) {}}
		for _, on := range []bool{true, true, false, false} {
			if err := s.relative(on); err != nil || c.relative != on {
				t.Errorf("relative %v: %v", on, err)
			}
		}
		c.deaf = true
		if err := s.relative(true); err == nil || kernel.Is(err, kernel.Precondition) {
			t.Errorf("a lost connection is no refusal: %v", err)
		}
	})
}
