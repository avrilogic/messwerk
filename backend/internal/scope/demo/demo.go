// Package demo is an oscilloscope that does not exist, for development and
// for the API tests: 1 kHz as on a probe's test hook, and a sine of 2 kHz.
package demo

import (
	"context"
	"math"
	"math/rand/v2"
	"time"

	"messwerk/internal/scope"
)

// Scope implements scope.Device.
type Scope struct{ started time.Time }

// New returns a connected oscilloscope.
func New() *Scope { return &Scope{time.Now()} }

var _ scope.Device = (*Scope)(nil)

// Run implements scope.Device.
func (s *Scope) Run(ctx context.Context, status func(scope.Status)) {
	status(scope.Status{Ready: true})
	<-ctx.Done()
}

// signals in volts over time.
var signals = [scope.Channels]func(t float64) float64{
	func(t float64) float64 {
		const period, rise = 1e-3, 6e-6
		_, f := math.Modf(t / period)
		if f < 0.5 {
			return 2 * (1 - math.Exp(-f*period/rise))
		}
		return 2 * math.Exp(-(f-0.5)*period/rise)
	},
	func(t float64) float64 { return 0.3 + 1.2*math.Sin(2*math.Pi*2000*t) },
}

func (s *Scope) samples(p scope.Plan, from float64, n int) scope.Samples {
	x := scope.Samples{Rate: p.Rate}
	for ch := range scope.Channels {
		if ch == 1 && !p.Both {
			break
		}
		x.Data[ch] = make([]byte, n)
		perCount := 5.12 / 128 / float64(p.Ranges[ch])
		for i := range n {
			v := 129.2 + signals[ch](from+float64(i)/float64(p.Rate))/perCount + rand.NormFloat64()*0.4
			x.Data[ch][i] = byte(max(0, min(255, math.Round(v))))
		}
	}
	return x
}

// Capture implements scope.Device.
func (s *Scope) Capture(ctx context.Context, p scope.Plan) (scope.Samples, error) {
	takes := time.Duration(float64(p.Samples) / float64(p.Rate) * float64(time.Second))
	t := time.NewTimer(max(takes, 50*time.Millisecond))
	defer t.Stop()
	select {
	case <-ctx.Done():
		return scope.Samples{}, ctx.Err()
	case <-t.C:
	}
	return s.samples(p, time.Since(s.started).Seconds(), p.Samples), nil
}

// Roll implements scope.Device.
func (s *Scope) Roll(ctx context.Context, p scope.Plan, piece func(scope.Samples)) error {
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	at := 0.0
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
		n := p.Rate / 20
		piece(s.samples(p, at, n))
		at += float64(n) / float64(p.Rate)
	}
}
