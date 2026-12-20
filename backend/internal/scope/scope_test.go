package scope

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"sync"
	"testing"
	"time"

	"messwerk/internal/kernel"
)

func near(t *testing.T, what string, got, want, tolerance float64) {
	t.Helper()
	if math.Abs(got-want) > tolerance || math.IsNaN(got) {
		t.Errorf("%s: %g, want %g ± %g", what, got, want, tolerance)
	}
}

// wave samples f, in volts, as the instrument would.
func wave(p Plan, ch int, zero float64, f func(t float64) float64) []byte {
	b := make([]byte, p.Samples)
	for i := range b {
		v := middle + zero + f(float64(i)/float64(p.Rate))/p.Ranges[ch].perCount()
		b[i] = byte(max(0, min(255, math.Round(v))))
	}
	return b
}

func sine(amplitude, mean, frequency float64) func(float64) float64 {
	return func(t float64) float64 { return mean + amplitude*math.Sin(2*math.Pi*frequency*t) }
}

func square(high, frequency, duty float64) func(float64) float64 {
	return func(t float64) float64 {
		if _, f := math.Modf(t*frequency + 0.3); f < duty {
			return high
		}
		return 0
	}
}

func TestCheck(t *testing.T) {
	if err := Defaults().Check(); err != nil {
		t.Errorf("the defaults: %v", err)
	}
	for name, change := range map[string]func(*Settings){
		"no channel":       func(s *Settings) { s.Channels[0].On = false },
		"volts per field":  func(s *Settings) { s.Channels[1].VoltsPerDiv = 3 },
		"probe":            func(s *Settings) { s.Channels[0].Probe = 0 },
		"position":         func(s *Settings) { s.Channels[0].Position = math.NaN() },
		"time per field":   func(s *Settings) { s.TimePerDiv = 3 },
		"trigger channel":  func(s *Settings) { s.Trigger.Source = 2 },
		"slope":            func(s *Settings) { s.Trigger.Slope = "" },
		"mode":             func(s *Settings) { s.Trigger.Mode = "single" },
		"trigger position": func(s *Settings) { s.Trigger.Position = 1.1 },
		"level":            func(s *Settings) { s.Trigger.Level = math.Inf(1) },
	} {
		s := Defaults()
		change(&s)
		if err := s.Check(); !kernel.Is(err, kernel.Invalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Whatever is chosen, the input range covers the screen, a picture has enough
// samples and the instrument can keep up.
func TestPlan(t *testing.T) {
	s := Defaults()
	for _, both := range []bool{false, true} {
		s.Channels[1].On = both
		for _, s.TimePerDiv = range TimesPerDiv {
			p := s.plan()
			if both && p.Rate > maxRateBoth {
				t.Errorf("%v with both channels: %d samples a second", s.TimePerDiv, p.Rate)
			}
			screen := s.screen().Seconds() * float64(p.Rate)
			if screen < 100 && p.Rate < maxRateBoth || !s.rolls() && float64(p.Samples) < 2*screen {
				t.Errorf("%v: a screen of %g samples, %d in all", s.TimePerDiv, screen, p.Samples)
			}
		}
	}
	for _, c := range []struct {
		volts, position float64
		want            Range
	}{{0.02, 0, 10}, {0.1, 0, 10}, {0.2, 0, 5}, {0.5, 0, 2}, {1, 0, 1}, {2, 0, 1}, {0.1, 4, 5}, {0.5, -3, 1}} {
		s.Channels[0].VoltsPerDiv, s.Channels[0].Position = c.volts, c.position
		if got := s.plan().Ranges[0]; got != c.want {
			t.Errorf("%g V per field at %g: range %d, want %d", c.volts, c.position, got, c.want)
		}
	}
}

func TestMeasurements(t *testing.T) {
	s := Defaults()
	s.Channels[0].Probe = 10
	p := s.plan()
	z := Zeros{{p.Ranges[0]: 2}}
	take := func(f func(float64) float64) Measurements {
		t.Helper()
		x := Samples{Rate: p.Rate}
		x.Data[0] = wave(p, 0, 2, f)
		frame, _ := s.frame(p, x, z)
		return frame.Traces[0].Measurements
	}

	m := take(sine(2, 0.5, 1234))
	near(t, "minimum", m.Min, -15, 0.5)
	near(t, "maximum", m.Max, 25, 0.5)
	near(t, "mean", m.Mean, 5, 0.4)
	near(t, "RMS", m.RMS, math.Hypot(5, 20/math.Sqrt2), 0.4)
	near(t, "frequency", m.Frequency, 1234, 1)
	near(t, "duty", m.Duty, 0.5, 0.01)

	m = take(square(3, 1000, 0.2))
	near(t, "frequency", m.Frequency, 1000, 0.5)
	near(t, "duty", m.Duty, 0.2, 0.002)

	s.Channels[0].Invert = true
	m = take(square(3, 1000, 0.2))
	near(t, "inverted minimum", m.Min, -30, 0.5)
	near(t, "inverted duty", m.Duty, 0.8, 0.002)
	s.Channels[0].Invert = false

	s.Channels[0].AC = true
	m = take(sine(2, 0.5, 1234))
	near(t, "AC mean", m.Mean, 0, 1e-9)
	near(t, "AC RMS", m.RMS, 20/math.Sqrt2, 0.2)
	s.Channels[0].AC = false

	if m = take(sine(0.05, 1, 1000)); m.Frequency != 0 {
		t.Errorf("noise has no frequency, not %g", m.Frequency)
	}
	if m = take(sine(7, 0, 1000)); !m.Clipped {
		t.Error("±7 V does not fit into the range")
	}
}

// The trigger stands at time zero, with the edge and the level asked for.
func TestTrigger(t *testing.T) {
	s := Defaults()
	f := sine(2, 0, 1000)
	for _, position := range []float64{0, 0.2, 1} {
		for _, slope := range []Slope{Rising, Falling} {
			for _, invert := range []bool{false, true} {
				s.Trigger.Position, s.Trigger.Slope, s.Trigger.Level, s.Channels[0].Invert = position, slope, 1, invert
				p := s.plan()
				x := Samples{Rate: p.Rate}
				x.Data[0] = wave(p, 0, 0, f)
				frame, ok := s.frame(p, x, Zeros{})
				if !ok || !frame.Triggered {
					t.Fatalf("%g %s %v: no trigger", position, slope, invert)
				}
				near(t, "start", frame.Start, -position*s.screen().Seconds(), 2*frame.Step)
				trace := frame.Traces[0]
				volts := func(at float64) float64 {
					i := int(math.Round((at - frame.Start) / frame.Step))
					i = max(0, min(len(trace.Low)-1, i))
					v := float64(trace.Low[i])
					if trace.High != nil {
						v = (v + float64(trace.High[i])) / 2
					}
					return v*trace.Scale + trace.Offset
				}
				near(t, "level at time zero", volts(0), 1, 0.15)
				// 50 µs to the side that is on the screen.
				side := 5e-5
				if position == 1 {
					side = -side
				}
				if up := volts(side) > volts(0); up != ((slope == Rising) == (side > 0)) {
					t.Errorf("%g %s %v: the wrong edge", position, slope, invert)
				}
			}
		}
	}
	s.Trigger.Level = 3
	p := s.plan()
	x := Samples{Rate: p.Rate}
	x.Data[0] = wave(p, 0, 0, f)
	if frame, ok := s.frame(p, x, Zeros{}); ok || frame.Triggered || len(frame.Traces) != 1 {
		t.Error("nothing crosses 3 V, but there is a picture to show in automatic mode")
	}
}

// A slow slope crosses the level many times because of the noise; only the one
// in the right direction counts. Near the end of its swing a signal still
// triggers.
func TestTriggerWithNoise(t *testing.T) {
	s := Defaults()
	s.TimePerDiv = 100 * time.Microsecond
	p := s.plan()
	noise := rand.New(rand.NewPCG(1, 2))
	for phase := range 20 {
		x := Samples{Rate: p.Rate}
		x.Data[0] = wave(p, 0, 0, func(t float64) float64 {
			return 1.2*math.Sin(2*math.Pi*(1000*t+float64(phase)/20)) + noise.NormFloat64()*0.03
		})
		for _, level := range []float64{0, 1.05, -1.05} {
			s.Trigger.Level = level
			f, ok := s.frame(p, x, Zeros{})
			if !ok {
				t.Fatalf("phase %d, %g V: no trigger", phase, level)
			}
			low := f.Traces[0].Low
			if middle := len(low) / 2; level == 0 && low[middle+len(low)/10] <= low[middle-len(low)/10] {
				t.Errorf("phase %d: it triggered on the falling slope", phase)
			}
		}
	}
}

// One sample out of thousands stays visible.
func TestSqueezeKeepsSpikes(t *testing.T) {
	x := make([]byte, 100_000)
	for i := range x {
		x[i] = 100
	}
	x[77_777] = 200
	low, high := squeeze(x)
	if len(low) != points || high[77_777*points/len(x)] != 200 || low[0] != 100 {
		t.Error("the spike is gone")
	}
}

// fake is a device with a signal on each channel.
type fake struct {
	mu      sync.Mutex
	signals [Channels]func(float64) float64
	fail    bool
	taken   int
	status  func(Status)
	ready   chan struct{}
}

func (f *fake) Run(ctx context.Context, status func(Status)) {
	f.status = status
	status(Status{Ready: true})
	close(f.ready)
	<-ctx.Done()
}

func (f *fake) take(p Plan) (Samples, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.taken++
	if f.fail {
		return Samples{}, errors.New("unplugged")
	}
	x := Samples{Rate: p.Rate}
	for ch := range Channels {
		if ch == 0 || p.Both {
			x.Data[ch] = wave(p, ch, 1.5, f.signals[ch])
		}
	}
	return x, nil
}

func (f *fake) Capture(_ context.Context, p Plan) (Samples, error) {
	time.Sleep(time.Millisecond)
	return f.take(p)
}

func (f *fake) Roll(ctx context.Context, p Plan, piece func(Samples)) error {
	p.Samples = p.Rate / 10
	for ctx.Err() == nil {
		x, err := f.take(p)
		if err != nil {
			return err
		}
		piece(x)
		time.Sleep(time.Millisecond)
	}
	return ctx.Err()
}

type memory struct{ z Zeros }

func (m *memory) Zeros() (Zeros, error)   { return m.z, nil }
func (m *memory) SaveZeros(z Zeros) error { m.z = z; return nil }

func bench(t *testing.T, one, two func(float64) float64) (*Service, *fake, *memory) {
	t.Helper()
	d, m := &fake{signals: [Channels]func(float64) float64{one, two}, ready: make(chan struct{})}, &memory{}
	s := NewService(d, m)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	<-d.ready
	return s, d, m
}

func flat(v float64) func(float64) float64 { return func(float64) float64 { return v } }

// wait watches until the view fits.
func wait(t *testing.T, s *Service, what string, fits func(View) bool) View {
	t.Helper()
	ch, end := s.Watch()
	defer end()
	deadline := time.After(5 * time.Second)
	for {
		if v := s.View(); fits(v) {
			return v
		}
		select {
		case <-ch:
		case <-deadline:
			t.Fatalf("%s: never happened; now %+v", what, s.View())
		}
	}
}

func TestAutoSet(t *testing.T) {
	for _, c := range []struct {
		name         string
		one, two     func(float64) float64
		volts        [Channels]float64
		on           [Channels]bool
		source       int
		level, shown float64 // periods on the screen
	}{
		{"1 kHz of a probe's hook", square(2, 1000, 0.5), flat(0), [2]float64{0.5, 1}, [2]bool{true, false}, 0, 1, 2},
		{"4 MHz", sine(1, 0, 4e6), flat(0), [2]float64{0.5, 1}, [2]bool{true, false}, 0, 0, 4},
		{"50 Hz on channel 2", flat(0), sine(4, 0, 50), [2]float64{1, 2}, [2]bool{false, true}, 1, 0, 2.5},
		{"both", sine(0.5, 1, 1000), sine(2, 0, 1000), [2]float64{0.5, 2}, [2]bool{true, true}, 1, 0, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, _, m := bench(t, c.one, c.two)
			m.z = Zeros{}
			if err := s.AutoSet(context.Background()); err != nil {
				t.Fatal(err)
			}
			set := s.View().Settings
			if err := set.Check(); err != nil {
				t.Error(err)
			}
			for ch := range Channels {
				if set.Channels[ch].On != c.on[ch] || c.on[ch] && set.Channels[ch].VoltsPerDiv != c.volts[ch] {
					t.Errorf("channel %d: %+v", ch+1, set.Channels[ch])
				}
			}
			if set.Trigger.Source != c.source {
				t.Errorf("trigger on channel %d", set.Trigger.Source+1)
			}
			near(t, "level", set.Trigger.Level, c.level, 0.15)
			v := wait(t, s, "a triggered picture", func(v View) bool {
				return v.Frame != nil && v.Frame.Triggered && len(v.Frame.Traces) == len(v.Settings.active())
			})
			for _, trace := range v.Frame.Traces {
				if trace.Channel == c.source {
					periods := trace.Measurements.Frequency * set.screen().Seconds()
					near(t, "periods", periods, c.shown, 0.1)
				}
			}
		})
	}
	s, _, _ := bench(t, flat(0), flat(3))
	before := s.View().Settings
	if err := s.AutoSet(context.Background()); !kernel.Is(err, kernel.Precondition) || s.View().Settings != before {
		t.Errorf("without a signal: %v", err)
	}
}

func (s Settings) active() (list []int) {
	for i, c := range s.Channels {
		if c.On {
			list = append(list, i)
		}
	}
	return list
}

func TestZero(t *testing.T) {
	s, d, m := bench(t, flat(0), flat(0))
	if err := s.Zero(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if len(m.z[1]) != len(Ranges) || m.z[0] != nil {
		t.Errorf("remembered %v", m.z)
	}
	near(t, "offset", m.z[1][1], 1.5, 0.6) // the fake rounds to whole steps
	d.mu.Lock()
	d.signals[1] = square(2, 1000, 0.5)
	d.mu.Unlock()
	if err := s.Zero(context.Background(), 1); !kernel.Is(err, kernel.Precondition) {
		t.Errorf("with a signal: %v", err)
	}
	if err := s.Zero(context.Background(), 2); !kernel.Is(err, kernel.Invalid) {
		t.Errorf("channel 3: %v", err)
	}
}

func TestRunStopSingle(t *testing.T) {
	s, d, _ := bench(t, sine(2, 0, 1000), flat(0))
	time.Sleep(20 * time.Millisecond)
	d.mu.Lock()
	if d.taken != 0 {
		t.Error("it samples although nobody watches")
	}
	d.mu.Unlock()
	wait(t, s, "a picture", func(v View) bool { return v.Running && v.Frame != nil && v.Frame.Triggered })

	set := s.View().Settings
	set.Trigger.Mode, set.Trigger.Level = Normal, 3
	if err := s.Set(set); err != nil {
		t.Fatal(err)
	}
	wait(t, s, "waiting for a trigger", func(v View) bool { return v.Waiting })
	s.Single()
	set.Trigger.Level = 0
	if err := s.Set(set); err != nil {
		t.Fatal(err)
	}
	v := wait(t, s, "the end of a single shot", func(v View) bool { return !v.Running })
	if v.Single || v.Waiting || !v.Frame.Triggered {
		t.Errorf("after a single shot: %+v", v)
	}

	// A stopped picture follows the settings.
	set.Trigger.Position = 0
	if err := s.Set(set); err != nil {
		t.Fatal(err)
	}
	near(t, "start of the stopped picture", s.View().Frame.Start, 0, 1e-5)
	last, err := s.Last()
	if err != nil || len(last.Traces[0].Low) != set.plan().Samples {
		t.Errorf("every sample: %v", err)
	}
}

func TestRoll(t *testing.T) {
	s, _, _ := bench(t, sine(2, 0, 10), flat(0))
	set := s.View().Settings
	set.TimePerDiv = 100 * time.Millisecond
	if err := s.Set(set); err != nil {
		t.Fatal(err)
	}
	v := wait(t, s, "a full screen", func(v View) bool {
		return v.Frame != nil && v.Frame.Rolling && v.Frame.Start <= -1
	})
	near(t, "width", v.Frame.Step*float64(len(v.Frame.Traces[0].Low)), 1, 0.001)
	// A job gets its turn although rolling has no end of its own.
	if err := s.AutoSet(context.Background()); err != nil {
		t.Error(err)
	}
	if err := s.Set(set); err != nil {
		t.Fatal(err)
	}
	s.Single()
	v = wait(t, s, "the end of a single screen", func(v View) bool { return !v.Running })
	near(t, "start", v.Frame.Start, -1, 1e-9)
}

func TestDeviceGoesAndComesBack(t *testing.T) {
	s, d, _ := bench(t, sine(2, 0, 1000), flat(0))
	wait(t, s, "a picture", func(v View) bool { return v.Frame != nil })
	d.mu.Lock()
	d.fail = true
	d.mu.Unlock()
	d.status(Status{Problem: "gone"})
	if err := s.AutoSet(context.Background()); !kernel.Is(err, kernel.Precondition) {
		t.Errorf("without a device: %v", err)
	}
	old := s.View().Frame
	d.mu.Lock()
	d.fail = false
	d.mu.Unlock()
	d.status(Status{Ready: true})
	wait(t, s, "a new picture", func(v View) bool { return v.Status.Ready && v.Frame != old })
}

// Last hands out the whole capture, of which the picture shows a part. Time
// zero must be the trigger in both.
func TestLastKeepsTimeZero(t *testing.T) {
	s := Defaults()
	s.Trigger.Level = 1
	p := s.plan()
	x := Samples{Rate: p.Rate}
	x.Data[0] = wave(p, 0, 0, sine(2, 0, 1000))
	frame, ok := s.frame(p, x, Zeros{})
	if !ok || frame.first == 0 {
		t.Fatal("the picture has to begin within the capture")
	}
	all, err := (&Service{frame: &frame, capture: x}).Last()
	if err != nil {
		t.Fatal(err)
	}
	trace := all.Traces[0]
	if len(trace.Low) != p.Samples {
		t.Fatalf("%d samples, want all %d", len(trace.Low), p.Samples)
	}
	at := int(math.Round(-all.Start / all.Step))
	near(t, "volts at the trigger", float64(trace.Low[at])*trace.Scale+trace.Offset, 1, 0.15)
}
