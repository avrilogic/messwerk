// Package demo is a multimeter that does not exist, for development and for
// the API tests.
package demo

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"messwerk/internal/meter"
)

// Meter implements meter.Device.
type Meter struct {
	mu       sync.Mutex
	function meter.Function
	rang     string // empty for automatic
	zero     float64
	relative bool
	started  time.Time
	now      chan struct{}
}

// New returns a meter that measures DC volts.
func New() *Meter {
	return &Meter{function: meter.VoltDC, started: time.Now(), now: make(chan struct{}, 1)}
}

var _ meter.Device = (*Meter)(nil)

// level and what swings around it, in base units.
var signals = map[meter.Function][2]float64{
	meter.VoltDC: {4.98, 0.02}, meter.VoltAC: {229.4, 0.8}, meter.MilliampDC: {0.0421, 0.003}, meter.MilliampAC: {0.011, 0.001},
	meter.AmpDC: {1.204, 0.05}, meter.AmpAC: {0.43, 0.01}, meter.Ohm: {9960, 12}, meter.Continuity: {math.Inf(1), 0},
	meter.Diode: {0.612, 0.002}, meter.Capacitance: {4.7e-8, 2e-10}, meter.Temperature: {22.4, 0.6},
}

// Run implements meter.Device.
func (m *Meter) Run(ctx context.Context, status func(meter.Status), reading func(meter.Reading)) {
	status(meter.Status{Ready: true})
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		reading(m.read())
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-m.now:
		}
	}
}

func (m *Meter) value() float64 {
	s := signals[m.function]
	t := time.Since(m.started).Seconds()
	return s[0] + s[1]*(math.Sin(t/7)+0.3*math.Sin(t*3.1))
}

var prefixes = []struct {
	name   string
	factor float64
}{{"M", 1e6}, {"k", 1e3}, {"", 1}, {"m", 1e-3}, {"µ", 1e-6}, {"n", 1e-9}}

func (m *Meter) read() meter.Reading {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.value() - m.zero
	r := meter.Reading{Function: m.function, AutoRange: m.rang == "", Relative: m.relative}
	unit := map[meter.Function]string{meter.Ohm: "Ω", meter.Continuity: "Ω", meter.Capacitance: "F", meter.Temperature: "°C",
		meter.MilliampDC: "A", meter.MilliampAC: "A", meter.AmpDC: "A", meter.AmpAC: "A"}[m.function]
	if unit == "" {
		unit = "V"
	}
	ranges := meter.Modes[slices.IndexFunc(meter.Modes, func(x meter.Mode) bool { return x.Function == m.function })].Ranges
	full, prefix := 6.0, prefixes[2]
	if len(ranges) > 0 {
		for _, name := range ranges {
			number, rest, _ := strings.Cut(name, " ")
			fmt.Sscan(number, &full)
			prefix = prefixes[slices.IndexFunc(prefixes, func(p struct {
				name   string
				factor float64
			}) bool {
				return p.name+unit == rest
			})]
			r.Range = name
			if name == m.rang || m.rang == "" && math.Abs(v) < full*prefix.factor {
				break
			}
		}
	} else if m.function == meter.Capacitance {
		full, prefix = 60, prefixes[5]
	} else if m.function == meter.Temperature {
		full = 600
	}
	r.Unit = prefix.name + unit
	if math.Abs(v) >= full*prefix.factor {
		r.Text, r.Overload = "OL", true
		return r
	}
	r.Text = fmt.Sprintf("%.*f", 3-int(math.Log10(full)), v/prefix.factor)
	var shown float64
	fmt.Sscan(r.Text, &shown)
	r.Value = shown * prefix.factor
	return r
}

// Select implements meter.Device.
func (m *Meter) Select(_ context.Context, f meter.Function, rang string) error {
	m.mu.Lock()
	m.function, m.rang, m.zero, m.relative = f, rang, 0, false
	m.mu.Unlock()
	m.wake()
	return nil
}

// Relative implements meter.Device.
func (m *Meter) Relative(_ context.Context, on bool) error {
	m.mu.Lock()
	m.zero, m.relative = 0, on
	if on {
		m.zero = m.value()
	}
	m.mu.Unlock()
	m.wake()
	return nil
}

func (m *Meter) wake() {
	select {
	case m.now <- struct{}{}:
	default:
	}
}
