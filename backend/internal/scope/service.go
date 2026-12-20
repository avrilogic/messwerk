package scope

import (
	"cmp"
	"context"
	"log/slog"
	"math"
	"slices"
	"sync"

	"messwerk/internal/kernel"
)

// Service runs the one oscilloscope. A single loop uses the device; calls
// change what the loop does next or hand it a job.
type Service struct {
	Device Device
	Store  Store

	mu       sync.Mutex
	status   Status
	settings Settings
	running  bool
	single   bool
	waiting  bool
	frame    *Frame
	// plan and capture belong to frame: every sample behind it.
	capture  Samples
	plan     Plan
	zeros    Zeros
	watchers map[chan struct{}]struct{}

	// jobs go to the loop; waits counts the calls that want to hand one over.
	jobs  chan job
	waits int
	wake  chan struct{}
	// stop ends the capture that is under way.
	stop context.CancelFunc
}

type job struct {
	do   func(ctx context.Context) error
	done chan error
}

// NewService returns a running oscilloscope with default settings.
func NewService(d Device, s Store) *Service {
	return &Service{
		Device: d, Store: s, settings: Defaults(), running: true,
		watchers: map[chan struct{}]struct{}{}, jobs: make(chan job), wake: make(chan struct{}, 1),
	}
}

// Run works until ctx ends.
func (s *Service) Run(ctx context.Context) {
	if z, err := s.Store.Zeros(); err != nil {
		slog.Error("read the offsets of the oscilloscope", "err", err)
	} else {
		s.zeros = z
	}
	go s.Device.Run(ctx, func(st Status) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.status = st
		s.changed(false)
	})
	for ctx.Err() == nil {
		s.mu.Lock()
		// Only while somebody looks: it is a lot of data.
		busy := s.status.Ready && s.running && len(s.watchers) > 0 && s.waits == 0
		set := s.settings
		now, stop := context.WithCancel(ctx)
		s.stop = stop
		s.mu.Unlock()

		var err error
		switch {
		case !busy:
			s.idle(ctx)
		case set.rolls():
			err = s.roll(now, set)
		default:
			err = s.shoot(now, set)
		}
		interrupted := now.Err() != nil
		stop()
		if err != nil && !interrupted {
			// The device connects anew and says so; until then there is
			// nothing to do.
			slog.Warn("oscilloscope", "err", err)
			s.idle(ctx)
		}
	}
}

// idle waits until something changes, and does a job if there is one.
func (s *Service) idle(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-s.wake:
	case j := <-s.jobs:
		j.done <- j.do(ctx)
	}
}

// changed tells the watchers, and the loop if it has to do something else
// (s.mu held).
func (s *Service) changed(interrupt bool) {
	s.tell()
	select {
	case s.wake <- struct{}{}:
	default:
	}
	if interrupt && s.stop != nil {
		s.stop()
	}
}

// tell wakes the watchers (s.mu held).
func (s *Service) tell() {
	for ch := range s.watchers {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// show publishes a picture if the settings are still the ones it was taken
// with.
func (s *Service) show(set Settings, p Plan, x Samples, f Frame, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settings != set || !s.running {
		return
	}
	waited := s.waiting
	s.waiting = !ok && (s.single || set.Trigger.Mode == Normal)
	if s.waiting && waited {
		return
	}
	if !s.waiting {
		s.frame, s.capture, s.plan = &f, x, p
		if s.single {
			s.running, s.single = false, false
		}
	}
	s.tell()
}

func (s *Service) shoot(ctx context.Context, set Settings) error {
	p := set.plan()
	x, err := s.Device.Capture(ctx, p)
	if err != nil {
		return err
	}
	f, ok := set.frame(p, x, s.zeros)
	s.show(set, p, x, f, ok)
	return nil
}

func (s *Service) roll(ctx context.Context, set Settings) error {
	p := set.plan()
	seen := Samples{Rate: p.Rate}
	err := s.Device.Roll(ctx, p, func(x Samples) {
		full := false
		for ch, piece := range x.Data {
			if piece == nil {
				continue
			}
			all := seen.Data[ch]
			if len(all)+len(piece) > cap(all) {
				// New memory, because pictures keep what they were made from.
				all = append(make([]byte, 0, 2*p.Samples+len(piece)), all...)
			}
			all = append(all, piece...)
			if over := len(all) - p.Samples; over >= 0 {
				all, full = all[over:], true
			}
			seen.Data[ch] = all
		}
		f, _ := set.frame(p, seen, s.zeros)
		// A single shot is done when the screen is full.
		s.mu.Lock()
		single := s.single
		s.mu.Unlock()
		if single && !full {
			s.peek(set, p, seen, f)
			return
		}
		s.show(set, p, seen, f, true)
	})
	if ctx.Err() != nil {
		return nil // somebody changed something
	}
	return err
}

// peek shows a picture that is not finished.
func (s *Service) peek(set Settings, p Plan, x Samples, f Frame) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settings == set && s.running {
		s.frame, s.capture, s.plan = &f, x, p
		s.tell()
	}
}

// Watch returns a channel that gets a value after every change, and a
// function that ends it. The instrument samples while somebody watches.
func (s *Service) Watch() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.watchers[ch] = struct{}{}
	s.changed(false)
	return ch, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.watchers, ch)
		if len(s.watchers) == 0 {
			s.changed(true)
		}
	}
}

// View is the present state.
type View struct {
	Status                   Status
	Settings                 Settings
	Running, Single, Waiting bool
	Frame                    *Frame
}

// View returns the present state.
func (s *Service) View() View {
	s.mu.Lock()
	defer s.mu.Unlock()
	return View{s.status, s.settings, s.running, s.single, s.running && s.waiting, s.frame}
}

// Set changes the settings.
func (s *Service) Set(set Settings) error {
	if err := set.Check(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settings != set {
		s.put(set)
	}
	return nil
}

// put makes settings count (s.mu held).
func (s *Service) put(set Settings) {
	s.settings = set
	if !s.running && s.frame != nil {
		// A stopped picture follows the settings as far as its samples reach.
		if f, ok := s.still(set); ok {
			s.frame = &f
		}
	}
	s.changed(true)
}

// still draws the last capture with other settings (s.mu held). The input
// ranges of the capture stay what they were.
func (s *Service) still(set Settings) (Frame, bool) {
	have := len(s.capture.Data[0]) + len(s.capture.Data[1])
	for ch, c := range set.Channels {
		if c.On && s.capture.Data[ch] == nil {
			return Frame{}, false
		}
	}
	if have == 0 || set.rolls() != s.frame.Rolling ||
		set.screen().Seconds()*float64(s.capture.Rate) > float64(max(len(s.capture.Data[0]), len(s.capture.Data[1]))) {
		return Frame{}, false
	}
	f, _ := set.frame(s.plan, s.capture, s.zeros)
	return f, true
}

// Start runs, Single runs until the next trigger, Stop keeps the picture.
func (s *Service) Start()  { s.drive(true, false) }
func (s *Service) Single() { s.drive(true, true) }
func (s *Service) Stop()   { s.drive(false, false) }

func (s *Service) drive(running, single bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.running, s.single, s.waiting = running, single, single
	s.changed(true)
}

// hand gives the loop a job and waits for it.
func (s *Service) hand(ctx context.Context, do func(ctx context.Context) error) error {
	s.mu.Lock()
	if !s.status.Ready {
		s.mu.Unlock()
		return kernel.Fail(kernel.Precondition, "the oscilloscope is not connected")
	}
	s.waits++
	s.changed(true)
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.waits--
		s.changed(false)
	}()
	j := job{do, make(chan error, 1)}
	select {
	case s.jobs <- j:
	case <-ctx.Done():
		return ctx.Err()
	}
	return <-j.done
}

func (s *Service) take(ctx context.Context, p Plan) (Samples, error) {
	x, err := s.Device.Capture(ctx, p)
	if err != nil && ctx.Err() == nil {
		slog.Warn("oscilloscope", "err", err)
		err = kernel.Fail(kernel.Precondition, "the connection to the oscilloscope was lost; try again in a moment")
	}
	return x, err
}

// AutoSet looks for a signal and sets everything to show it.
func (s *Service) AutoSet(ctx context.Context) error {
	return s.hand(ctx, func(ctx context.Context) error {
		var looks []look
		// From fast to slow: a slow look at a fast signal sees a wrong, slower
		// one, so the first look with enough periods counts.
		for _, rate := range []int{16e6, 1e6, 100e3} {
			p := Plan{Rate: rate, Ranges: [Channels]Range{1, 1}, Both: true, Samples: 65536}
			x, err := s.take(ctx, p)
			if err != nil {
				return err
			}
			l := look{rate: rate}
			for ch := range Channels {
				l.channels[ch] = measure(x.Data[ch])
			}
			looks = append(looks, l)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		set, err := s.settings.auto(looks, s.zeros)
		if err != nil {
			return err
		}
		s.running, s.single, s.waiting = true, false, false
		s.put(set)
		return nil
	})
}

// Zero measures what a channel shows with its probe on ground.
func (s *Service) Zero(ctx context.Context, ch int) error {
	if ch < 0 || ch >= Channels {
		return kernel.Fail(kernel.Invalid, "the channel must be 1 or 2")
	}
	return s.hand(ctx, func(ctx context.Context) error {
		z := map[Range]float64{}
		for _, r := range Ranges {
			x, err := s.take(ctx, Plan{Rate: 1e6, Ranges: [Channels]Range{r, r}, Both: true, Samples: 32768})
			if err != nil {
				return err
			}
			if z[r], err = offset(measure(x.Data[ch])); err != nil {
				return err
			}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		// A new array, because a picture may be in the making with the old one.
		zeros := s.zeros
		zeros[ch] = z
		if err := s.Store.SaveZeros(zeros); err != nil {
			return err
		}
		s.zeros = zeros
		s.changed(false)
		return nil
	})
}

// offset is the zero of an input that hangs on ground.
func offset(st stats) (float64, error) {
	z := st.mean - middle
	if st.high-st.low > 8 || math.Abs(z) > 24 {
		return 0, kernel.Fail(kernel.Precondition, "there is a signal; connect the probe's tip with its ground clip first")
	}
	return z, nil
}

// Last returns every sample of the last capture.
func (s *Service) Last() (Frame, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.frame == nil {
		return Frame{}, kernel.Fail(kernel.Precondition, "there is no picture yet")
	}
	f := *s.frame
	f.Step = 1 / float64(s.capture.Rate)
	// Time zero stays where the picture has it.
	f.Start -= float64(f.first) * f.Step
	if f.Rolling {
		f.Start = -float64(max(len(s.capture.Data[0]), len(s.capture.Data[1]))) * f.Step
	}
	traces := make([]Trace, len(f.Traces))
	for i, t := range f.Traces {
		t.Low, t.High = s.capture.Data[t.Channel], nil
		traces[i] = t
	}
	f.Traces = traces
	return f, nil
}

// Edge is where a signal crosses a level.
type Edge struct {
	// At is the time in seconds, seen from the trigger.
	At     float64
	Rising bool
}

// Edges returns where the last capture of a channel crosses a level in
// volts, at most so many. Without a level it takes the middle of the signal.
// more says that there are others.
func (s *Service) Edges(ch int, level *float64, most int) (list []Edge, used float64, more bool, err error) {
	if level != nil && (math.IsNaN(*level) || math.IsInf(*level, 0)) {
		return nil, 0, false, kernel.Fail(kernel.Invalid, "the level must be a number of volts")
	}
	f, err := s.Last()
	if err != nil {
		return nil, 0, false, err
	}
	i := slices.IndexFunc(f.Traces, func(t Trace) bool { return t.Channel == ch })
	if i < 0 {
		return nil, 0, false, kernel.Fail(kernel.Precondition, "the last picture does not have this channel; switch it on")
	}
	t := f.Traces[i]
	st := measure(t.Low)
	used = (t.Measurements.Min + t.Measurements.Max) / 2
	if level != nil {
		used = *level
	}
	at := (used - t.Offset) / t.Scale
	for _, up := range []bool{true, false} {
		n := 0
		edges(t.Low, at, up, st.hysteresis(at, up), func(e float64) bool {
			n++
			list = append(list, Edge{At: f.Start + e*f.Step, Rising: up == (t.Scale > 0)})
			return n <= most
		})
	}
	slices.SortFunc(list, func(a, b Edge) int { return cmp.Compare(a.At, b.At) })
	if len(list) > most {
		list, more = list[:most], true
	}
	return list, used, more, nil
}
