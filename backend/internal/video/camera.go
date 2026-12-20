package video

import (
	"cmp"
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"
)

const (
	// lookEvery is how often a picture is checked for changes.
	lookEvery = 250 * time.Millisecond
	// lingers keeps a device open for the next page, so switching between
	// pages does not close and open it.
	lingers = 3 * time.Second
	// retryAfter is the pause before a device that failed is opened again.
	retryAfter = time.Second
	// missingAfter is how long without a frame means that there is none.
	missingAfter = 3 * time.Second
	liveQuality  = 80
)

// camera is a device with everything that happens to it. Service.mu guards
// its fields; the goroutines of a session do the slow work outside of it.
type camera struct {
	source Source
	here   bool // plugged in

	viewers int       // pages that show it
	until   time.Time // keeps it open a moment longer
	session *session
	retry   time.Time
	problem string

	setup   Setup
	options Options
	version int64 // of options

	live      bool
	newest    *Frame
	lastFrame time.Time
	frames    int // since counted
	counted   time.Time
	rate      float64

	lookers int // who want live pictures
	jpeg    []byte
	fresh   chan struct{} // closed when there is a new jpeg

	watch  watch
	looked time.Time

	listening    bool
	listenRetry  time.Time
	soundProblem string
	peak, level  float64
	ears         map[chan Sound]struct{}

	run *run
}

// session is the time a device is open.
type session struct {
	ctx    context.Context
	cancel context.CancelFunc
	dev    Device // nil until it is open
	over   bool
	wake   chan struct{} // there is a new frame to look at
	work   sync.WaitGroup
}

// open reports whether the device can be operated now (Service.mu held).
func (c *camera) open() bool {
	x := c.session
	return x != nil && x.dev != nil && !x.over && x.ctx.Err() == nil
}

// run is a recording that runs.
type run struct {
	r      *Recording
	tape   Tape
	ending bool
	done   chan struct{}
	err    error // of saving; set before done is closed
}

// arrange opens or closes a device, as wanted (s.mu held).
func (s *Service) arrange(c *camera, now time.Time) {
	wanted := c.here && s.ctx.Err() == nil && (c.viewers > 0 || c.run != nil || now.Before(c.until))
	switch {
	case wanted && c.session == nil && !now.Before(c.retry):
		ctx, cancel := context.WithCancel(s.ctx)
		c.session = &session{ctx: ctx, cancel: cancel, wake: make(chan struct{}, 1)}
		s.work.Add(1)
		go s.play(c, c.session)
	case !wanted && c.session != nil:
		c.session.cancel()
	}
	if x := c.session; x != nil && x.dev != nil && !x.over && c.setup.Card != "" && !c.listening && !now.Before(c.listenRetry) {
		if s.hasCard(c.setup.Card) {
			c.listening = true
			x.work.Add(1)
			go s.listen(c, x, c.setup.Card)
		} else {
			c.soundProblem = "the sound card that was chosen is not plugged in"
		}
	}
}

// play is a whole session.
func (s *Service) play(c *camera, x *session) {
	defer s.work.Done()
	err := s.stream(c, x)
	stopped := x.ctx.Err() != nil
	x.cancel()
	s.mu.Lock()
	x.over = true
	s.mu.Unlock()
	x.work.Wait()

	s.mu.Lock()
	defer s.mu.Unlock()
	c.session, c.live, c.rate = nil, false, 0
	if !stopped {
		c.problem, c.retry = "the device stopped", s.Now().Add(retryAfter)
		if err != nil {
			c.problem = err.Error()
		}
	}
	s.arrange(c, s.Now())
	s.tell()
}

func (s *Service) stream(c *camera, x *session) error {
	s.mu.Lock()
	config, recording := s.configs[c.source.ID], c.run != nil
	setup := config.Setup
	if recording { // it comes back after a gap: the picture must fit into the video
		again := c.setup
		setup = &again
	}
	s.mu.Unlock()

	dev, err := s.Devices.Open(c.source.ID)
	if err != nil {
		return err
	}
	defer dev.Close()
	if setup != nil {
		if err := dev.Apply(setup.Mode); err != nil {
			return err
		}
	}
	for _, id := range slices.Sorted(maps.Keys(config.Controls)) {
		if _, err := dev.Set(id, config.Controls[id]); err != nil {
			slog.Warn("set a control as it was", "device", c.source.Name, "control", id, "err", err)
		}
	}
	mode, options, err := dev.State()
	if err != nil {
		return err
	}

	s.mu.Lock()
	switch {
	case recording && mode != c.setup.Mode:
		s.mu.Unlock()
		return errOtherMode
	case setup != nil:
		c.setup = *setup
		c.setup.Mode = mode
	default:
		c.setup = first(c.source, mode, options)
	}
	c.options = options
	c.version++
	c.problem, c.lastFrame = "", s.Now()
	c.frames, c.counted = 0, s.Now()
	x.dev = dev
	x.work.Add(1)
	go s.look(c, x)
	s.arrange(c, s.Now())
	s.tell()
	s.mu.Unlock()

	return dev.Stream(x.ctx, func(f Frame) { s.frame(c, x, f) })
}

func (s *Service) frame(c *camera, x *session, f Frame) {
	s.mu.Lock()
	c.newest, c.lastFrame = &f, s.Now()
	c.frames++
	if !c.live {
		c.live, c.problem = true, ""
		s.tell()
	}
	var tape Tape
	if c.run != nil {
		tape = c.run.tape
	}
	s.mu.Unlock()
	if tape != nil {
		tape.Frame(f)
	}
	select {
	case x.wake <- struct{}{}:
	default: // still busy with an older one
	}
}

// look makes the live pictures and watches for changes. When it is too slow
// it leaves frames out, which a recording does not notice.
func (s *Service) look(c *camera, x *session) {
	defer x.work.Done()
	for {
		select {
		case <-x.ctx.Done():
			return
		case <-x.wake:
		}
		s.mu.Lock()
		f, wanted, use, now := c.newest, c.lookers > 0, bothFields, s.Now()
		if c.setup.Interlaced {
			use = oneField
		}
		due := now.Sub(c.looked) >= lookEvery
		s.mu.Unlock()

		// A damaged frame is left out; the next one comes soon.
		if wanted {
			if b, err := f.encode(use, liveQuality); err == nil {
				s.mu.Lock()
				c.jpeg = b
				close(c.fresh)
				c.fresh = make(chan struct{})
				s.mu.Unlock()
			}
		}
		if due {
			if g, err := f.grid(); err == nil {
				s.mu.Lock()
				c.watch.look(g, thresholds[s.rule(c).Changes], now)
				c.looked = now
				s.mu.Unlock()
			}
		}
	}
}

func (s *Service) listen(c *camera, x *session, card string) {
	defer x.work.Done()
	err := s.Microphone.Listen(x.ctx, card, func(p Sound) {
		s.mu.Lock()
		c.soundProblem = ""
		c.peak = max(c.peak, p.level())
		var tape Tape
		if c.run != nil {
			tape = c.run.tape
		}
		for ear := range c.ears {
			select {
			case ear <- p:
			default: // too slow; it hears a gap
			}
		}
		s.mu.Unlock()
		if tape != nil {
			tape.Sound(p)
		}
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	c.listening, c.peak, c.level = false, 0, 0
	if x.ctx.Err() == nil {
		c.soundProblem, c.listenRetry = "the sound stopped", s.Now().Add(retryAfter)
		if err != nil {
			c.soundProblem = err.Error()
		}
		s.tell()
	}
}

// beat looks after everything that happens without a frame: what is late,
// what is over, what has to be opened again.
func (s *Service) beat() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now, busy := s.Now(), false
	free, err := s.Store.Free()
	if err != nil {
		slog.Error("look how much room there is", "err", err)
		free = minFree // unknown; do not cut a recording because of it
	}
	s.free = free
	for _, c := range s.cameras {
		s.arrange(c, now)
		if c.session == nil && c.run == nil {
			continue
		}
		busy = true
		c.level, c.peak = c.peak, 0
		if span := now.Sub(c.counted); span >= time.Second {
			c.rate = float64(c.frames) / span.Seconds()
			c.frames, c.counted = 0, now
		}
		if c.session != nil && c.session.dev != nil && now.Sub(c.lastFrame) >= missingAfter {
			c.live, c.problem = false, "no picture arrives; is the source switched on, and is it the right input?"
		}
		if r := c.run; r != nil && !r.ending {
			why := s.rule(c).over(progress{
				ran: now.Sub(r.r.d.StartedAt), still: c.watch.still(now), without: now.Sub(c.lastFrame), free: free,
			})
			select {
			case <-r.tape.Failed():
				why = Failure
			default:
			}
			if why != "" {
				s.finish(c, why)
			}
		}
	}
	if busy {
		s.tell()
	}
}

// finish ends the recording of c; an empty reason means that the service
// stops (s.mu held). Closing the file takes a moment and happens beside.
func (s *Service) finish(c *camera, why Reason) {
	x, now := c.run, s.Now()
	if x.ending {
		return
	}
	x.ending = true
	s.work.Add(1)
	go func() {
		defer s.work.Done()
		if err := x.tape.Close(); err != nil {
			slog.Error("write the video", "recording", x.r.d.ID, "err", err)
			why = cmp.Or(why, Failure)
			if why == ByHand {
				why = Failure
			}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if why == "" {
			x.err = x.r.Interrupt(now)
		} else {
			x.err = x.r.End(why, now)
		}
		if x.err == nil {
			var saved *Recording
			if saved, x.err = s.Store.Save(x.r); x.err == nil {
				x.r = saved
			}
		}
		if x.err != nil {
			slog.Error("save the recording", "recording", x.r.d.ID, "err", x.err)
		}
		c.run, c.until = nil, now.Add(lingers)
		close(x.done)
		s.tell()
	}()
}
