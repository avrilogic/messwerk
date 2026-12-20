package video

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"messwerk/internal/kernel"
)

const (
	defaultPage = 25
	maxPage     = 100
)

var errOtherMode = errors.New("the device came back with another picture than the recording has")

// Service holds the use cases and the present state of every device.
type Service struct {
	Devices    Devices
	Microphone Microphone
	Recorder   Recorder
	Store      Store
	Now        kernel.Clock
	NewID      kernel.IDs
	// Ticks comes a few times a second.
	Ticks <-chan time.Time

	ctx  context.Context
	work sync.WaitGroup // sessions and recordings that are being closed

	mu       sync.Mutex
	cameras  map[string]*camera
	cards    []Card
	configs  map[string]Config
	free     int64
	watchers map[chan struct{}]struct{}
}

// Run looks after the devices until ctx ends and then until every video is
// complete.
func (s *Service) Run(ctx context.Context) {
	if err := s.interrupt(); err != nil {
		slog.Error("end the videos of the last run", "err", err)
	}
	configs, err := s.Store.Configs()
	if err != nil {
		slog.Error("read the settings of the video devices", "err", err)
	}
	s.mu.Lock()
	s.ctx, s.cameras, s.configs = ctx, map[string]*camera{}, maps.Clone(configs)
	if s.configs == nil {
		s.configs = map[string]Config{}
	}
	s.mu.Unlock()

	s.work.Add(1)
	go func() {
		defer s.work.Done()
		s.Devices.Run(ctx, s.plugged)
	}()
	for {
		select {
		case <-s.Ticks:
			s.beat()
		case <-ctx.Done():
			s.mu.Lock()
			for _, c := range s.cameras {
				if c.run != nil {
					s.finish(c, "")
				}
			}
			s.mu.Unlock()
			s.work.Wait()
			return
		}
	}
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

func (s *Service) plugged(p Plugged) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.cameras {
		c.here = false
	}
	for _, src := range p.Sources {
		c := s.cameras[src.ID]
		if c == nil {
			c = &camera{fresh: make(chan struct{}), ears: map[chan Sound]struct{}{}}
			s.cameras[src.ID] = c
			if set := s.configs[src.ID].Setup; set != nil {
				c.setup = *set
			}
		}
		if src.Card != c.source.Card && s.configs[src.ID].Setup == nil && c.run == nil {
			c.setup.Card = src.Card // the sound can come after the picture
		}
		c.source, c.here, c.retry = src, true, time.Time{}
	}
	s.cards = p.Cards
	now := s.Now()
	for _, c := range s.cameras {
		if !c.here {
			c.problem = ""
		}
		s.arrange(c, now)
	}
	s.tell()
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

// camera finds a device (s.mu held).
func (s *Service) camera(id string) (*camera, error) {
	if c := s.cameras[id]; c != nil {
		return c, nil
	}
	return nil, kernel.Fail(kernel.NotFound, "this video device is not plugged in")
}

// hasCard says whether a sound card is plugged in (s.mu held).
func (s *Service) hasCard(id string) bool {
	return slices.ContainsFunc(s.cards, func(k Card) bool { return k.ID == id })
}

// rule is when recordings of c end (s.mu held).
func (s *Service) rule(c *camera) Rule {
	if r := s.configs[c.source.ID].Rule; r != nil {
		return *r
	}
	return Rule{Changes: NormalChanges}
}

// Show keeps a device open until the returned function is called.
func (s *Service) Show(id string) (func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.camera(id)
	if err != nil {
		return nil, err
	}
	c.viewers++
	s.arrange(c, s.Now())
	return sync.OnceFunc(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		c.viewers--
		c.until = s.Now().Add(lingers)
	}), nil
}

// Pictures sends one live picture after the other, each as a JPEG, until
// send fails or ctx ends. Whoever is slow gets fewer.
func (s *Service) Pictures(ctx context.Context, id string, send func(jpeg []byte) error) error {
	hide, err := s.Show(id)
	if err != nil {
		return err
	}
	defer hide()
	s.mu.Lock()
	c := s.cameras[id]
	c.lookers++
	fresh := c.fresh
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		c.lookers--
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-fresh:
		}
		s.mu.Lock()
		b := c.jpeg
		fresh = c.fresh
		s.mu.Unlock()
		if err := send(b); err != nil {
			return err
		}
	}
}

// Hear sends the sound of a device until send fails or ctx ends.
func (s *Service) Hear(ctx context.Context, id string, send func(Sound) error) error {
	hide, err := s.Show(id)
	if err != nil {
		return err
	}
	defer hide()
	ear := make(chan Sound, 50)
	s.mu.Lock()
	c := s.cameras[id]
	c.ears[ear] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(c.ears, ear)
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case p := <-ear:
			if err := send(p); err != nil {
				return err
			}
		}
	}
}

// Photo returns the present picture as a JPEG in full size.
func (s *Service) Photo(id string) ([]byte, error) {
	s.mu.Lock()
	c, err := s.camera(id)
	if err == nil && !c.live {
		err = kernel.Fail(kernel.Precondition, "there is no picture yet")
	}
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	f, interlaced := c.newest, c.setup.Interlaced
	s.mu.Unlock()
	return f.photo(interlaced)
}

// Configure changes how a device is used. The driver takes the nearest it
// can; View shows what that is.
func (s *Service) Configure(id string, set Setup) error {
	if err := set.check(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.camera(id)
	if err != nil {
		return err
	}
	if c.run != nil {
		return kernel.Fail(kernel.Precondition, "a recording is running; stop it before you change the picture")
	}
	if set.Card != "" && !s.hasCard(set.Card) {
		return kernel.Fail(kernel.Invalid, "there is no such sound card")
	}
	if err := s.remember(c, func(k *Config) { k.Setup = &set }); err != nil {
		return err
	}
	same := c.setup.Mode == set.Mode && c.setup.Card == set.Card
	c.setup = set
	if c.session != nil && !same {
		c.session.cancel() // and comes back with the new setup
		c.live = false
	}
	c.retry, c.listenRetry = time.Time{}, time.Time{}
	s.arrange(c, s.Now())
	s.tell()
	return nil
}

// remember changes what is kept of a device (s.mu held).
func (s *Service) remember(c *camera, change func(*Config)) error {
	all := maps.Clone(s.configs)
	k := all[c.source.ID]
	k.Controls = maps.Clone(k.Controls)
	if k.Controls == nil {
		k.Controls = map[uint32]int64{}
	}
	change(&k)
	all[c.source.ID] = k
	if err := s.Store.SaveConfigs(all); err != nil {
		return err
	}
	s.configs = all
	return nil
}

// SetRule says when recordings of a device end by themselves, also the one
// that runs.
func (s *Service) SetRule(id string, r Rule) error {
	if err := r.check(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.camera(id)
	if err != nil {
		return err
	}
	defer s.tell()
	return s.remember(c, func(k *Config) { k.Rule = &r })
}

// open returns the open device, to change its controls.
func (s *Service) open(id string) (*camera, Device, []Control, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.camera(id)
	if err != nil {
		return nil, nil, nil, err
	}
	if !c.open() {
		return nil, nil, nil, kernel.Fail(kernel.Precondition, "the device is not open at the moment; try again")
	}
	return c, c.session.dev, c.options.Controls, nil
}

// SetControl adjusts a device, also while it records.
func (s *Service) SetControl(id string, control uint32, value int64) error {
	c, dev, controls, err := s.open(id)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(controls, func(k Control) bool { return k.ID == control })
	if i < 0 {
		return kernel.Fail(kernel.NotFound, "the device has no such control")
	}
	k := controls[i]
	if value < k.Min || value > k.Max {
		return kernel.Fail(kernel.Invalid, "%s goes from %d to %d", k.Name, k.Min, k.Max)
	}
	if controls, err = dev.Set(control, value); err != nil {
		return kernel.Fail(kernel.Precondition, "the device refused it: %v", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c.options.Controls = controls
	c.version++
	s.tell()
	if k.Kind == Button {
		return nil // something that happens once
	}
	return s.remember(c, func(k *Config) { k.Controls[control] = value })
}

// ResetControls sets every control back to what the driver calls normal.
func (s *Service) ResetControls(id string) error {
	c, dev, controls, err := s.open(id)
	if err != nil {
		return err
	}
	now := controls
	for _, k := range controls {
		if k.Kind == Button || k.Value == k.Default {
			continue
		}
		// One can be locked by another that is still to come; it is the
		// driver's word that counts in the end.
		if list, err := dev.Set(k.ID, k.Default); err == nil {
			now = list
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c.options.Controls = now
	c.version++
	s.tell()
	return s.remember(c, func(k *Config) { clear(k.Controls) })
}

// Start records a device from now on.
func (s *Service) Start(id, name string) (*Recording, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.camera(id)
	if err != nil {
		return nil, err
	}
	if c.run != nil {
		return nil, kernel.Fail(kernel.Precondition, "this device is being recorded already")
	}
	if !c.live || s.ctx.Err() != nil {
		return nil, kernel.Fail(kernel.Precondition, "there is no picture that could be recorded")
	}
	if free, err := s.Store.Free(); err != nil {
		return nil, err
	} else if free < minFree {
		return nil, kernel.Fail(kernel.Exhausted, "the disk is full: %d MB are left, at least %d must stay free", free>>20, minFree>>20)
	}
	now := s.Now()
	r, err := NewRecording(s.NewID(), name, c.source.Name, c.setup, now)
	if err != nil {
		return nil, err
	}
	if err := s.Store.Insert(r); err != nil {
		return nil, err
	}
	tape, err := s.Recorder.Start(Take{File: s.Store.File(r.d.ID), Setup: c.setup, Start: now})
	if err != nil {
		return nil, errors.Join(kernel.Fail(kernel.Precondition, "%v", err), s.Store.Delete(r))
	}
	c.run = &run{r: r, tape: tape, done: make(chan struct{})}
	s.tell()
	return r, nil
}

// running finds the camera that records id (s.mu held).
func (s *Service) running(id uuid.UUID) *camera {
	for _, c := range s.cameras {
		if c.run != nil && c.run.r.d.ID == id {
			return c
		}
	}
	return nil
}

// Stop ends a recording and returns once its video is complete.
func (s *Service) Stop(id uuid.UUID) (*Recording, error) {
	s.mu.Lock()
	c := s.running(id)
	if c == nil {
		defer s.mu.Unlock()
		r, err := s.Store.Get(id)
		if err != nil {
			return nil, err
		}
		return nil, r.End(ByHand, s.Now()) // it has ended, and says so
	}
	x := c.run
	s.finish(c, ByHand)
	s.tell()
	s.mu.Unlock()
	<-x.done
	return x.r, x.err
}

// Get returns a recording.
func (s *Service) Get(id uuid.UUID) (Summary, error) {
	r, err := s.Store.Get(id)
	if err != nil {
		return Summary{}, err
	}
	return Summary{Data: r.d, Size: s.Store.Size(id)}, nil
}

// File returns a recording and where its video is.
func (s *Service) File(id uuid.UUID) (Data, string, error) {
	r, err := s.Store.Get(id)
	if err != nil {
		return Data{}, "", err
	}
	return r.d, s.Store.File(id), nil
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
	list, err := s.Store.List(before, size+1)
	if err != nil || len(list) <= size {
		return list, uuid.Nil(), err
	}
	return list[:size], list[size-1].ID, nil
}

// load returns the recording if it is still the version the caller read
// (s.mu held).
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

// Rename gives a recording another name.
func (s *Service) Rename(id uuid.UUID, version int64, name string) (*Recording, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	if c := s.running(id); c != nil {
		c.run.r = r
		s.tell()
	}
	return r, nil
}

// Delete removes a recording that has ended, with its video.
func (s *Service) Delete(id uuid.UUID, version int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.load(id, version)
	if err != nil {
		return err
	}
	if err := r.CheckDelete(); err != nil {
		return err
	}
	return s.Store.Delete(r)
}

// View is the present state.
type View struct {
	Devices []DeviceView
	Cards   []Card
	// Free is how many bytes the disk has left.
	Free int64
	// Camera is the device that was asked for; nil if there is none.
	Camera *CameraView
}

// DeviceView is a device in the list.
type DeviceView struct {
	Source
	// Since is when its recording began; zero without one.
	Since time.Time
}

// CameraView is everything about one device.
type CameraView struct {
	ID string
	// Here: it is plugged in. Open: it is in use, so Setup and Options are its
	// own and not remembered. Live: pictures arrive.
	Here, Open, Live bool
	// Problem says why there is no picture, SoundProblem why no sound.
	Problem, SoundProblem string
	Setup                 Setup
	Rule                  Rule
	Options               Options
	// Version changes with Options.
	Version int64
	// Rate is how many pictures a second arrive.
	Rate float64
	// Still is how long the picture has not changed, Movement how near it is
	// to a change (1 is one).
	Still    time.Duration
	Movement float64
	// Level is the loudest sound lately, 0 to 1.
	Level   float64
	Running *RunningView
}

// RunningView is a recording that runs.
type RunningView struct {
	Summary
	// Lost is how many frames the recorder was too slow for.
	Lost int
	// Saving: it has ended, the file is being completed.
	Saving bool
}

// View returns the present state with one device in full.
func (s *Service) View(id string) View {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := View{Cards: s.cards, Free: s.free}
	for _, c := range s.cameras {
		if c.here || c.run != nil {
			d := DeviceView{Source: c.source}
			if c.run != nil {
				d.Since = c.run.r.d.StartedAt
			}
			v.Devices = append(v.Devices, d)
		}
	}
	slices.SortFunc(v.Devices, func(a, b DeviceView) int {
		return strings.Compare(a.Name+"\x00"+a.ID, b.Name+"\x00"+b.ID)
	})
	c := s.cameras[id]
	if c == nil {
		return v
	}
	now := s.Now()
	v.Camera = &CameraView{
		ID: id, Here: c.here, Open: c.open(), Live: c.live, Problem: c.problem, SoundProblem: c.soundProblem,
		Setup: c.setup, Rule: s.rule(c), Options: c.options, Version: c.version,
		Rate: c.rate, Movement: c.watch.movement, Level: c.level,
	}
	if c.watch.seen {
		v.Camera.Still = c.watch.still(now)
	}
	if c.setup.Card == "" {
		v.Camera.SoundProblem = ""
	}
	if x := c.run; x != nil {
		v.Camera.Running = &RunningView{
			Summary: Summary{Data: x.r.d, Size: s.Store.Size(x.r.d.ID)}, Lost: x.tape.Lost(), Saving: x.ending,
		}
	}
	return v
}
