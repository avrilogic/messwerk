package hantek365

import (
	"encoding/hex"
	"strings"
	"testing"

	"messwerk/internal/meter"
)

// Packets as the real meter sent them on 2026-12-20.
func TestDecode(t *testing.T) {
	for _, c := range []struct {
		packet, text, unit, rang string
		function                 meter.Function
		value                    float64
		auto, relative           bool
	}{
		{"a02b3035313820343104408005", "51.8", "mV", "600 mV", meter.VoltDC, 0.0518, true, false},
		{"a02d3030303820343104408080", "-0.8", "mV", "600 mV", meter.VoltDC, -0.0008, true, false},
		{"a02b3030303120341404408000", "0.1", "mV", "600 mV", meter.VoltDC, 0.0001, false, true},
		{"a02b3030323720312904008000", "0.027", "V", "6 V", meter.VoltAC, 0.027, true, false},
		{"a02b3f303a3f20312104102" + "03d", "OL", "MΩ", "6 MΩ", meter.Ohm, 0, true, false},
		{"a02b3f303a3f20310004048000", "OL", "V", "", meter.Diode, 0, false, false},
		{"a02b3f303a3f2034010408203d", "OL", "Ω", "", meter.Continuity, 0, false, false},
		{"a02b3030303020322006000400", "0.00", "nF", "", meter.Capacitance, 0, true, false},
		{"a02b4b37373320302004000200", "OL", "°C", "", meter.Temperature, 0, true, false},
		{"a02d3030303020323104404000", "0.00", "mA", "60 mA", meter.MilliampDC, 0, true, false},
		{"a02b3030303420312904004000", "0.004", "A", "", meter.AmpAC, 0.004, true, false},
	} {
		b, err := hex.DecodeString(c.packet + "0d0a")
		if err != nil {
			t.Fatal(err)
		}
		r, ok := decode(b)
		want := meter.Reading{Function: c.function, Text: c.text, Unit: c.unit, Value: c.value, Overload: c.text == "OL", Range: c.rang, AutoRange: c.auto, Relative: c.relative}
		if !ok || r != want {
			t.Errorf("%s:\n got %+v %v\nwant %+v", c.packet, r, ok, want)
		}
	}
	for _, s := range []string{"aa", "dd", strings.Repeat("00", packetLength)} {
		b, _ := hex.DecodeString(s)
		if _, ok := decode(b); ok {
			t.Errorf("%s is no reading", s)
		}
	}
}

// Every range the core offers has to be one the display can name.
func TestRangeNames(t *testing.T) {
	names := map[string]bool{}
	for _, unit := range []string{"mV", "V", "mA", "Ω", "kΩ", "MΩ"} {
		f := map[string]meter.Function{"V": meter.VoltDC, "A": meter.MilliampDC, "Ω": meter.Ohm}[string([]rune(unit)[len([]rune(unit))-1:])]
		for dec := range 4 {
			names[rangeName(f, dec, unit)] = true
		}
	}
	for _, m := range meter.Modes {
		for _, r := range m.Ranges {
			if !names[r] {
				t.Errorf("%s: the meter never reports the range %q", m.Function, r)
			}
		}
		if _, ok := codes[m.Function]; !ok {
			t.Errorf("no code for %s", m.Function)
		}
	}
}
