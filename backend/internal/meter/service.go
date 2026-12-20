package meter

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"
	"uuid"

	"messwerk/internal/kernel"
)

const (
	defaultPage = 25
	maxPage     = 100
	// maxHistory is about ten minutes at two readings a second, and the longer
	// the interval, the more.
	maxHistory = 1200
)

// Service holds the use cases and the present state of the one meter.
type Service struct {
	Device   Device
	Store    Store
	Settings Settings
	Now      kernel.Clock
	NewID    kernel.IDs

	mu       sync.Mutex
	status   Status
	reading  *Reading
	history  []Point // all of one function
	pace     pace    // which readings go into history and running
	measured Function
	running  *Recording
	points   int64 // of running
	watchers map[chan struct{}]struct{}
}

// Run reads the meter until ctx ends.
func (s *Service) Run(ctx context.Context) {
	if err := s.interrupt(); err != nil {
		slog.Error("end the recordings of the last run", "err", err)
	}
	every, err := s.Settings.Interval()
	if err == nil {
		err = checkInterval(every)
	}
	if err != nil {
		slog.Error("read the interval of the multimeter; taking every reading", "err", err)
		every = 0
	}
	s.mu.Lock()
	s.pace = pace{every: every}
	s.mu.Unlock()
	s.Device.Run(ctx, s.setStatus, s.take)
}

// interrupt ends what a stop of the service left running.
func (s *Service) interrupt() error {
	list, err := s.Store.Unfinished()
	if err != nil {
		return err
	}
	for _, u := range list {
		if err := u.Recording.Interrupt(u.Last); err != nil {
			return err
		}
		if _, err := s.Store.Save(u.Recording); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) setStatus(st Status) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = st
	if !st.Ready {
		s.reading = nil
	}
	s.tell()
}

func (s *Service) take(r Reading) {
	r.At = s.Now()
	s.mu.Lock()
	if s.measured != r.Function {
		s.history, s.measured = nil, r.Function
		s.pace.restart()
	}
	s.reading = &r
	var into uuid.UUID
	if s.pace.takes(r.At) {
		if len(s.history) == maxHistory {
			s.history = s.history[1:]
		}
		s.history = append(s.history, r.point())
		if s.running != nil && s.running.Takes(r) {
			into = s.running.d.ID
		}
	}
	s.mu.Unlock()

	if into != uuid.Nil() {
		if err := s.Store.Append(into, r.point()); err != nil {
			slog.Error("add a point to the recording", "recording", into, "err", err)
		} else {
			s.mu.Lock()
			s.points++
			s.mu.Unlock()
		}
	}
	s.mu.Lock()
	s.tell()
	s.mu.Unlock()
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
	if s.watchers == nil {
		s.watchers = map[chan struct{}]struct{}{}
	}
	s.watchers[ch] = struct{}{}
	return ch, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.watchers, ch)
	}
}

// View is the present state.
type View struct {
	Status  Status
	Reading *Reading
	// Interval is the time between two points of the curve; 0: every reading.
	Interval time.Duration
	// Running is the recording that runs.
	Running *Summary
}

// View returns the present state.
func (s *Service) View() View {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := View{Status: s.status, Reading: s.reading, Interval: s.pace.every}
	if s.running != nil {
		v.Running = &Summary{Data: s.running.d, Points: s.points}
	}
	return v
}

// History returns the curve of the present function, or only what came after
// a time.
func (s *Service) History(after time.Time) []Point {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := len(s.history)
	for i > 0 && s.history[i-1].At.After(after) {
		i--
	}
	return slices.Clone(s.history[i:])
}

// SetInterval sets how often a reading goes into the curve and into
// recordings. The display goes on showing every one.
func (s *Service) SetInterval(d time.Duration) error {
	if err := checkInterval(d); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if d == s.pace.every {
		return nil
	}
	if s.running != nil {
		return kernel.Fail(kernel.Precondition, "a recording is running; stop it before you change the interval")
	}
	if err := s.Settings.SaveInterval(d); err != nil {
		return err
	}
	s.pace = pace{every: d}
	s.tell()
	return nil
}

// Select switches the meter.
func (s *Service) Select(ctx context.Context, f Function, rang string) error {
	if err := checkMode(f, rang); err != nil {
		return err
	}
	s.mu.Lock()
	r := s.running
	s.mu.Unlock()
	if r != nil && r.d.Function != f {
		return kernel.Fail(kernel.Precondition, "a recording is running; stop it before you measure something else")
	}
	return s.Device.Select(ctx, f, rang)
}

// Relative counts from the present value on, or from zero again.
func (s *Service) Relative(ctx context.Context, on bool) error {
	s.mu.Lock()
	r := s.running
	s.mu.Unlock()
	if r != nil {
		return kernel.Fail(kernel.Precondition, "a recording is running; stop it before you change what zero means")
	}
	return s.Device.Relative(ctx, on)
}

// Start records the present function from now on.
func (s *Service) Start(name string) (*Recording, error) {
	s.mu.Lock()
	now, every := s.reading, s.pace.every
	s.mu.Unlock()
	if now == nil {
		return nil, kernel.Fail(kernel.Precondition, "the multimeter shows nothing that could be recorded")
	}
	r, err := NewRecording(s.NewID(), name, now.Function, every, s.Now())
	if err != nil {
		return nil, err
	}
	// The store allows one running recording, so two callers cannot both win.
	if err := s.Store.Insert(r); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.running, s.points = r, 0
	s.pace.restart() // its first point is not an interval away
	s.tell()
	return r, nil
}

// Stop ends a running recording.
func (s *Service) Stop(id uuid.UUID) (*Recording, error) {
	r, err := s.Store.Get(id)
	if err != nil {
		return nil, err
	}
	if err := r.Stop(s.Now()); err != nil {
		return nil, err
	}
	if r, err = s.Store.Save(r); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running != nil && s.running.d.ID == id {
		s.running = nil
	}
	s.tell()
	return r, nil
}

// Get returns a recording with its curve.
func (s *Service) Get(id uuid.UUID) (*Recording, []Point, error) {
	r, err := s.Store.Get(id)
	if err != nil {
		return nil, nil, err
	}
	p, err := s.Store.Points(id)
	return r, p, err
}

// List returns a page, newest first, and the id the next page starts after,
// zero on the last page.
func (s *Service) List(before uuid.UUID, size int) ([]Summary, uuid.UUID, error) {
	if size < 0 || size > maxPage {
		return nil, uuid.Nil(), kernel.Fail(kernel.Invalid, "page size must be 1 to %d", maxPage)
	}
	if size == 0 {
		size = defaultPage
	}
	// One more row tells whether there is a next page.
	rows, err := s.Store.List(before, size+1)
	if err != nil || len(rows) <= size {
		return rows, uuid.Nil(), err
	}
	return rows[:size], rows[size-1].ID, nil
}

// Rename gives a recording another name.
func (s *Service) Rename(id uuid.UUID, version int64, name string) (*Recording, error) {
	r, err := s.load(id, version)
	if err != nil {
		return nil, err
	}
	if err := r.Rename(name); err != nil {
		return nil, err
	}
	if r, err = s.Store.Save(r); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running != nil && s.running.d.ID == id {
		s.running = r
		s.tell()
	}
	return r, nil
}

// Delete removes a recording that has ended.
func (s *Service) Delete(id uuid.UUID, version int64) error {
	r, err := s.load(id, version)
	if err != nil {
		return err
	}
	if err := r.CheckDelete(); err != nil {
		return err
	}
	return s.Store.Delete(r)
}

// load returns the recording if it is still the version the caller read.
func (s *Service) load(id uuid.UUID, version int64) (*Recording, error) {
	r, err := s.Store.Get(id)
	if err != nil {
		return nil, err
	}
	if r.d.Version != version {
		return nil, kernel.Fail(kernel.Conflict, "the recording was changed in the meantime; reload it")
	}
	return r, nil
}
