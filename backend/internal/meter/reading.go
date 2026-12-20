// Package meter is the multimeter: what it shows, switching it, and
// recordings of it. This package is its core: readings (reading.go), the
// aggregate Recording (recording.go), the use cases (service.go) and the
// ports (ports.go). USB, files and protobuf live in the packages below it.
package meter

import (
	"slices"
	"time"

	"messwerk/internal/kernel"
)

// Function is a kind of measurement.
type Function string

const (
	VoltDC      Function = "volt_dc"
	VoltAC      Function = "volt_ac"
	MilliampDC  Function = "milliamp_dc"
	MilliampAC  Function = "milliamp_ac"
	AmpDC       Function = "amp_dc"
	AmpAC       Function = "amp_ac"
	Ohm         Function = "ohm"
	Continuity  Function = "continuity"
	Diode       Function = "diode"
	Capacitance Function = "capacitance"
	Temperature Function = "temperature"
)

// Mode is a function with the ranges that can be chosen for it. Without a
// choice the meter picks the range itself.
type Mode struct {
	Function Function
	Ranges   []string
}

// Modes are everything the meter can do, in the order of its dial.
var Modes = []Mode{
	{VoltDC, []string{"60 mV", "600 mV", "6 V", "60 V", "600 V", "800 V"}},
	{VoltAC, []string{"60 mV", "600 mV", "6 V", "60 V", "600 V"}},
	{MilliampDC, []string{"60 mA", "600 mA"}},
	{MilliampAC, []string{"60 mA", "600 mA"}},
	{AmpDC, nil},
	{AmpAC, nil},
	{Ohm, []string{"600 Ω", "6 kΩ", "60 kΩ", "600 kΩ", "6 MΩ", "60 MΩ"}},
	{Continuity, nil},
	{Diode, nil},
	{Capacitance, nil},
	{Temperature, nil},
}

// checkMode refuses what the meter does not have.
func checkMode(f Function, rang string) error {
	i := slices.IndexFunc(Modes, func(m Mode) bool { return m.Function == f })
	if i < 0 {
		return kernel.Fail(kernel.Invalid, "the meter cannot measure %q", f)
	}
	if rang != "" && !slices.Contains(Modes[i].Ranges, rang) {
		return kernel.Fail(kernel.Invalid, "there is no range %q for this measurement", rang)
	}
	return nil
}

// Reading is what the meter shows at one moment.
type Reading struct {
	At       time.Time
	Function Function
	// Text and Unit are the display, e.g. "-51.8" and "mV".
	Text, Unit string
	// Value is in volts, amperes, ohms, farads or degrees Celsius, and means
	// nothing if Overload.
	Value    float64
	Overload bool
	// Range is one of the ranges of Modes, or empty.
	Range     string
	AutoRange bool
	Relative  bool
}

// Point is a reading in a curve.
type Point struct {
	At       time.Time
	Value    float64
	Overload bool
}

func (r Reading) point() Point { return Point{At: r.At, Value: r.Value, Overload: r.Overload} }
