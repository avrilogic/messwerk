package logic

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"messwerk/internal/kernel"
)

// State is what the logic analyzer does.
type State string

const (
	Idle State = "idle"
	// Waiting for the trigger.
	Waiting State = "waiting"
	Taking  State = "taking"
)

// Service runs the one logic analyzer and keeps the last capture.
type Service struct {
	Device Device
	Now    kernel.Clock

	begin chan struct{}

	mu       sync.Mutex
	status   Status
	settings Settings
	state    State
	taken    int // samples of the capture that runs
	problem  string
	capture  *Capture
	number   int
	end      context.CancelFunc
	watchers map[chan struct{}]struct{}
}

// NewService returns a service that Run brings to life.
func NewService(d Device, now kernel.Clock) *Service {
	return &Service{
		Device: d, Now: now, begin: make(chan struct{}, 1), settings: Defaults(), state: Idle, watchers: map[chan struct{}]struct{}{},
	}
}

// Run looks after the device and takes captures until ctx ends.
func (s *Service) Run(ctx context.Context) {
	var running sync.WaitGroup
	defer running.Wait()
	running.Go(func() {
		s.Device.Run(ctx, func(st Status) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.status = st
			s.tell()
		})
	})
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.begin:
			s.take(ctx)
		}
	}
}

// tell wakes everybody who watches (s.mu held).
func (s *Service) tell() {
	for ch := range s.watchers {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Watch returns a channel that gets a value after every change, and a
// function that ends it.
func (s *Service) Watch() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.watchers[ch] = struct{}{}
	return ch, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.watchers, ch)
	}
}

// View is the present state.
type View struct {
	Status   Status
	Settings Settings
	State    State
	// Taken is how much of the running capture is there, from 0 to 1.
	Taken float64
	// Problem says why the last capture failed.
	Problem string
	// Capture is the last one, or nil.
	Capture *Capture
}

// View returns the present state.
func (s *Service) View() View {
	s.mu.Lock()
	defer s.mu.Unlock()
	return View{s.status, s.settings, s.state, min(float64(s.taken)/float64(max(s.settings.samples(), 1)), 1), s.problem, s.capture}
}

// Capture returns the last capture if it is still the one that is meant; 0
// means any.
func (s *Service) Capture(number int) (*Capture, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.capture == nil {
		return nil, kernel.Fail(kernel.Precondition, "nothing was captured yet")
	}
	if number != 0 && number != s.capture.Number {
		return nil, kernel.Fail(kernel.NotFound, "this capture is gone; only the last one is kept")
	}
	return s.capture, nil
}

// Start begins a capture.
func (s *Service) Start(set Settings) error {
	if err := set.Check(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.status.Ready {
		return kernel.Fail(kernel.Precondition, "the logic analyzer is not connected")
	}
	if s.state != Idle {
		return kernel.Fail(kernel.Precondition, "a capture is running; stop it first")
	}
	s.settings, s.taken, s.problem, s.state = set, 0, "", Taking
	if set.Trigger.Edge != None {
		s.state = Waiting
	}
	s.begin <- struct{}{} // there is room, because only one can run
	s.tell()
	return nil
}

// Stop ends a capture. What is there already stays, unless it waits for its
// trigger.
func (s *Service) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.end != nil {
		s.end()
	} else if s.state != Idle {
		// It has not really begun.
		select {
		case <-s.begin:
			s.state = Idle
			s.tell()
		default:
		}
	}
}

// tellEvery is how often a running capture tells how far it is.
const tellEvery = 200 * time.Millisecond

func (s *Service) take(ctx context.Context) {
	ctx, end := context.WithCancel(ctx)
	defer end()
	s.mu.Lock()
	set := s.settings
	s.end = end
	s.mu.Unlock()

	t := newTaker(set)
	p := Plan{Rate: set.Rate, Wide: set.Wide()}
	if set.Trigger.Edge == None {
		p.Samples = t.want
	}
	var told time.Time
	piece := func(b []byte) bool {
		more := t.add(b)
		if now := s.Now(); now.Sub(told) >= tellEvery {
			told = now
			s.mu.Lock()
			if t.trigger >= 0 {
				s.state, s.taken = Taking, t.pos-t.start
			}
			s.tell()
			s.mu.Unlock()
		}
		return more
	}
	var err error
	for {
		err = s.Device.Stream(ctx, p, piece)
		if errors.Is(err, ErrOverrun) && t.trigger < 0 && t.pos > 0 && ctx.Err() == nil {
			// Still waiting for the trigger: go on looking, with a small gap.
			t.reset()
			continue
		}
		break
	}
	c := t.capture()

	s.mu.Lock()
	defer s.mu.Unlock()
	s.end, s.state, s.taken = nil, Idle, 0
	if err != nil && !errors.Is(err, ErrOverrun) && ctx.Err() == nil {
		slog.Error("capture with the logic analyzer", "err", err)
		s.problem = "The capture failed: " + err.Error() + "."
		c = nil
	} else if c == nil && errors.Is(err, ErrOverrun) {
		s.problem = "The logic analyzer sends nothing."
	}
	if c != nil {
		s.number++
		c.Number, c.At, c.Cut = s.number, s.Now(), errors.Is(err, ErrOverrun)
		s.capture = c
	}
	s.tell()
}
