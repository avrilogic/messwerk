package video

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"messwerk/internal/kernel"
)

// bench is a service with devices, a recorder and a clock the test moves.
type bench struct {
	t     *testing.T
	s     *Service
	ticks chan time.Time

	mu      sync.Mutex
	now     time.Time
	plugged func(Plugged)
	open    map[string]*fake
	fails   error // of opening
	tapes   []*reel
	rows    map[uuid.UUID]Data
	configs map[string]Config
	free    int64
	end     func()
}

func newBench(t *testing.T, rows ...Data) *bench {
	b := &bench{
		t: t, ticks: make(chan time.Time), now: start, open: map[string]*fake{}, rows: map[uuid.UUID]Data{}, free: 1 << 40,
		configs: map[string]Config{"b": {Setup: &Setup{Mode: Mode{Width: 640, Height: 480, Format: "MJPG"}}, Controls: map[uint32]int64{7: 3}}},
	}
	for _, r := range rows {
		b.rows[r.ID] = r
	}
	b.s = &Service{Devices: b, Microphone: b, Recorder: b, Store: &shelf{b}, NewID: uuid.NewV7, Ticks: b.ticks, Now: b.clock}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { b.s.Run(ctx); close(done) }()
	b.end = sync.OnceFunc(func() { cancel(); <-done })
	t.Cleanup(b.end)
	b.until("the devices are known", func() bool { return len(b.s.View("").Devices) == 2 })
	return b
}

func (b *bench) clock() time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.now
}

// pass moves the clock and lets the service look after everything.
func (b *bench) pass(d time.Duration) {
	b.mu.Lock()
	b.now = b.now.Add(d)
	now := b.now
	b.mu.Unlock()
	b.ticks <- now
	b.ticks <- now // the first one has been dealt with
}

func (b *bench) until(what string, ok func() bool) {
	b.t.Helper()
	for range 1000 {
		if ok() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	b.t.Fatalf("it does not happen that %s", what)
}

func (b *bench) sources(list ...string) (p Plugged) {
	for _, id := range list {
		p.Sources = append(p.Sources, map[string]Source{
			"a": {ID: "a", Name: "Grabber", Card: "A"},
			"b": {ID: "b", Name: "Camera"},
		}[id])
	}
	p.Cards = []Card{{ID: "A"}}
	return p
}

func (b *bench) Run(ctx context.Context, plugged func(Plugged)) {
	b.mu.Lock()
	b.plugged = plugged
	b.mu.Unlock()
	plugged(b.sources("a", "b"))
	<-ctx.Done()
}

func (b *bench) Open(id string) (Device, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fails != nil {
		return nil, b.fails
	}
	d := &fake{
		b: b, frames: make(chan Frame), broken: make(chan error, 1), values: map[uint32]int64{7: 1, 8: 0},
		mode: Mode{Standard: "PAL", Format: "YUYV", Width: 64, Height: 48, Rate: 25},
	}
	b.open[id] = d
	return d, nil
}

func (b *bench) device(id string) *fake {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.open[id]
}

func (b *bench) Listen(ctx context.Context, card string, sound func(Sound)) error {
	for ctx.Err() == nil {
		sound(Sound{At: b.clock(), PCM: []byte{0, 0x40, 0, 0x40}})
		time.Sleep(time.Millisecond)
	}
	return ctx.Err()
}

func (b *bench) Start(t Take) (Tape, error) {
	r := &reel{take: t, failed: make(chan struct{})}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.tapes = append(b.tapes, r)
	return r, nil
}

// fake is an open device that sends what the test puts into frames.
type fake struct {
	b      *bench
	mode   Mode
	frames chan Frame
	broken chan error
	mu     sync.Mutex
	values map[uint32]int64
	closed bool
}

func (d *fake) Apply(m Mode) error {
	if m.Width > 640 {
		m.Width, m.Height = 640, 480
	}
	d.mode = m
	return nil
}

func (d *fake) State() (Mode, Options, error) {
	c, _ := d.Set(0, 0)
	return d.mode, Options{Interlaced: true, Controls: c}, nil
}

func (d *fake) Set(id uint32, v int64) ([]Control, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if id != 0 {
		d.values[id] = v
	}
	return []Control{
		{ID: 7, Name: "Brightness", Kind: Slider, Max: 10, Step: 1, Default: 5, Value: d.values[7]},
		{ID: 8, Name: "Once", Kind: Button, Max: 1, Value: 0},
	}, nil
}

func (d *fake) Stream(ctx context.Context, frame func(Frame)) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-d.broken:
			return err
		case f := <-d.frames:
			frame(f)
		}
	}
}

func (d *fake) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	return nil
}

// reel is a tape that remembers what it got.
type reel struct {
	take   Take
	failed chan struct{}
	mu     sync.Mutex
	frames int
	sounds int
	closed bool
}

func (r *reel) Frame(Frame)             { r.mu.Lock(); defer r.mu.Unlock(); r.frames++ }
func (r *reel) Sound(Sound)             { r.mu.Lock(); defer r.mu.Unlock(); r.sounds++ }
func (r *reel) Lost() int               { return 0 }
func (r *reel) Failed() <-chan struct{} { return r.failed }
func (r *reel) count() (int, bool)      { r.mu.Lock(); defer r.mu.Unlock(); return r.frames, r.closed }
func (r *reel) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	select {
	case <-r.failed:
		return errors.New("broken")
	default:
		return nil
	}
}

// shelf is the part of a store these tests need.
type shelf struct{ *bench }

func (b *shelf) Insert(r *Recording) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.rows[r.d.ID] = r.d
	return nil
}

func (b *shelf) Get(id uuid.UUID) (*Recording, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if d, ok := b.rows[id]; ok {
		return Restore(d), nil
	}
	return nil, kernel.Fail(kernel.NotFound, "no")
}

func (b *shelf) Save(r *Recording) (*Recording, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	d := r.d
	if b.rows[d.ID].Version != d.Version {
		return nil, kernel.Fail(kernel.Conflict, "changed")
	}
	d.Version++
	b.rows[d.ID] = d
	return Restore(d), nil
}

func (b *shelf) Delete(r *Recording) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.rows, r.d.ID)
	return nil
}

func (b *shelf) Unfinished() (list []Unfinished, err error) {
	for _, d := range b.rows {
		if d.State == Running {
			list = append(list, Unfinished{Restore(d), start.Add(-time.Minute)})
		}
	}
	return list, nil
}

func (b *shelf) List(uuid.UUID, int) ([]Summary, error) { return nil, nil }
func (b *shelf) Size(uuid.UUID) int64                   { return 42 }
func (b *shelf) File(id uuid.UUID) string               { return id.String() }
func (b *shelf) Free() (int64, error)                   { b.mu.Lock(); defer b.mu.Unlock(); return b.free, nil }
func (b *shelf) Configs() (map[string]Config, error)    { return b.configs, nil }
func (b *shelf) SaveConfigs(c map[string]Config) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.configs = maps.Clone(c)
	return nil
}

func (b *bench) row(id uuid.UUID) Data { b.mu.Lock(); defer b.mu.Unlock(); return b.rows[id] }

// show opens a device and sends a first frame.
func (b *bench) show(id string) (hide func()) {
	b.t.Helper()
	hide, err := b.s.Show(id)
	if err != nil {
		b.t.Fatal(err)
	}
	b.until("the device opens", func() bool { return b.device(id) != nil })
	b.send(id, 50)
	b.until("there is a picture", func() bool { return b.s.View(id).Camera.Live })
	return hide
}

// send gives the device a frame and waits until it was looked at.
func (b *bench) send(id string, light float64) {
	f := scene(64, 48, func(_, _ int) float64 { return light })
	f.At = b.clock()
	b.device(id).frames <- f
	b.until("the picture is looked at", func() bool {
		b.s.mu.Lock()
		defer b.s.mu.Unlock()
		return b.s.Now().Sub(b.s.cameras[id].looked) < lookEvery
	})
}

func (b *bench) start(id string) uuid.UUID {
	b.t.Helper()
	r, err := b.s.Start(id, " tape ")
	if err != nil {
		b.t.Fatal(err)
	}
	return r.d.ID
}

func TestDeviceIsOpenWhileSomebodyLooks(t *testing.T) {
	b := newBench(t)
	if _, err := b.s.Show("nothing"); !kernel.Is(err, kernel.NotFound) {
		t.Errorf("an unknown device: %v", err)
	}
	if _, err := b.s.Photo("a"); !kernel.Is(err, kernel.Precondition) {
		t.Errorf("a photo without a picture: %v", err)
	}
	hide := b.show("a")
	first := b.device("a")
	v := b.s.View("a").Camera
	if !v.Here || v.Setup.Shape != "4:3" || !v.Setup.Interlaced || v.Setup.Card != "A" || v.Rule.Still != 0 {
		t.Errorf("how a grabber begins: %+v", v)
	}
	if b.device("b") != nil {
		t.Error("the other device must stay closed")
	}
	if p, err := b.s.Photo("a"); err != nil || len(p) == 0 {
		t.Errorf("photo: %v", err)
	}
	if !v.Open {
		t.Error("it is in use")
	}
	hide()
	b.pass(lingers - time.Second)
	if first.closed {
		t.Error("it closes at once")
	}
	b.pass(time.Second)
	b.until("it closes", func() bool { first.mu.Lock(); defer first.mu.Unlock(); return first.closed })
	// What it can do is still shown, but nobody may take it for the present state.
	if v := b.s.View("a").Camera; v.Open || v.Setup.Shape != "4:3" {
		t.Errorf("after closing: %+v", v)
	}
}

func TestLivePicturesAndSound(t *testing.T) {
	b := newBench(t)
	defer b.show("a")()
	ctx, cancel := context.WithCancel(t.Context())
	got := make(chan []byte)
	ended := make(chan error)
	go func() {
		ended <- b.s.Pictures(ctx, "a", func(j []byte) error { got <- j; return nil })
	}()
	b.until("somebody looks", func() bool {
		b.s.mu.Lock()
		defer b.s.mu.Unlock()
		return b.s.cameras["a"].lookers == 1
	})
	go func() { b.device("a").frames <- scene(64, 48, func(_, _ int) float64 { return 99 }) }()
	if j := <-got; len(j) < 100 || j[0] != 0xff {
		t.Errorf("no JPEG: %d bytes", len(j))
	}
	cancel()
	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if err := b.s.Pictures(t.Context(), "nothing", nil); !kernel.Is(err, kernel.NotFound) {
		t.Error(err)
	}
	b.until("sound arrives", func() bool {
		b.ticks <- b.clock()
		time.Sleep(5 * time.Millisecond)
		return b.s.View("a").Camera.Level > 0
	})
}

func TestSettingsBelongToTheirDevice(t *testing.T) {
	b := newBench(t)
	defer b.show("b")()
	if v := b.s.View("b").Camera; v.Setup.Format != "MJPG" || v.Setup.Width != 640 || b.device("b").values[7] != 3 {
		t.Errorf("what was remembered: %+v, control %v", v.Setup, b.device("b").values)
	}
	defer b.show("a")()

	old := b.device("a")
	set := b.s.View("a").Camera.Setup
	set.Width, set.Height, set.Shape = 2000, 1000, "16:9"
	if err := b.s.Configure("a", set); err != nil {
		t.Fatal(err)
	}
	b.until("it opens again", func() bool { return b.device("a") != old })
	b.send("a", 50)
	if v := b.s.View("a").Camera; v.Setup.Width != 640 || v.Setup.Shape != "16:9" {
		t.Errorf("the driver's nearest is shown: %+v", v.Setup)
	}
	if err := b.s.SetControl("a", 7, 9); err != nil {
		t.Fatal(err)
	}
	if err := b.s.SetControl("a", 8, 1); err != nil {
		t.Fatal(err)
	}
	if err := b.s.SetControl("a", 7, 11); !kernel.Is(err, kernel.Invalid) {
		t.Errorf("too much: %v", err)
	}
	if err := b.s.SetControl("a", 99, 1); !kernel.Is(err, kernel.NotFound) {
		t.Errorf("no such control: %v", err)
	}
	if err := b.s.SetRule("a", Rule{Still: time.Minute, Changes: LargeChanges}); err != nil {
		t.Fatal(err)
	}
	b.mu.Lock()
	a, other := b.configs["a"], b.configs["b"]
	b.mu.Unlock()
	if !maps.Equal(a.Controls, map[uint32]int64{7: 9}) || a.Setup.Shape != "16:9" || a.Rule.Still != time.Minute {
		t.Errorf("remembered: %+v", a)
	}
	if other.Setup.Format != "MJPG" || other.Controls[7] != 3 || other.Rule != nil {
		t.Errorf("the other device was changed: %+v", other)
	}
	if err := b.s.ResetControls("a"); err != nil || b.device("a").values[7] != 5 {
		t.Errorf("reset: %v %v", b.device("a").values, err)
	}
	for _, bad := range []Setup{{}, {Mode: Mode{Width: 9999, Height: 1}}, {Mode: Mode{Width: 64, Height: 48}, Shape: "1:1"}, {Mode: Mode{Width: 64, Height: 48}, Card: "Z"}} {
		if err := b.s.Configure("a", bad); !kernel.Is(err, kernel.Invalid) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
}

func TestRecording(t *testing.T) {
	b := newBench(t)
	if _, err := b.s.Start("a", "x"); !kernel.Is(err, kernel.Precondition) {
		t.Errorf("start without a picture: %v", err)
	}
	hide := b.show("a")
	if _, err := b.s.Start("a", " "); !kernel.Is(err, kernel.Invalid) {
		t.Errorf("without a name: %v", err)
	}
	id := b.start("a")
	if _, err := b.s.Start("a", "x"); !kernel.Is(err, kernel.Precondition) {
		t.Errorf("twice: %v", err)
	}
	defer b.show("b")()
	second := b.start("b") // two devices at the same time
	hide()                 // a recording needs nobody who looks
	for range 5 {
		b.pass(time.Second)
		b.send("a", 50)
		b.send("b", 50)
	}
	set := b.s.View("a").Camera.Setup
	if err := b.s.Configure("a", set); !kernel.Is(err, kernel.Precondition) {
		t.Errorf("another setup while it records: %v", err)
	}
	if err := b.s.SetControl("a", 7, 2); err != nil {
		t.Errorf("a control while it records: %v", err)
	}
	if err := b.s.Delete(id, 1); !kernel.Is(err, kernel.Precondition) {
		t.Errorf("delete while it runs: %v", err)
	}
	if _, err := b.s.Rename(id, 1, "birthday"); err != nil || b.s.View("a").Camera.Running.Name != "birthday" {
		t.Errorf("rename while it runs: %v", err)
	}
	r, err := b.s.Stop(id)
	if err != nil || r.d.State != Finished || r.d.Reason != ByHand || r.d.Name != "birthday" || r.d.EndedAt.Sub(r.d.StartedAt) != 5*time.Second {
		t.Errorf("stop: %+v %v", r, err)
	}
	if n, closed := b.tapes[0].count(); n != 5 || !closed || b.tapes[0].take.Setup != set {
		t.Errorf("%d frames on tape, closed %v", n, closed)
	}
	if _, err := b.s.Stop(id); !kernel.Is(err, kernel.Precondition) {
		t.Errorf("stop twice: %v", err)
	}
	if b.s.View("a").Camera.Running != nil || b.s.View("b").Camera.Running == nil || b.row(second).State != Running {
		t.Error("the other recording must go on")
	}
	if err := b.s.Delete(id, 3); err != nil {
		t.Errorf("delete: %v", err)
	}
	b.end()
	if d := b.row(second); d.State != Interrupted || !b.tapes[1].closed {
		t.Errorf("after the service stopped: %+v", d)
	}
}

// The tape is at its end: the recording stops by itself.
func TestStopWhenThePictureIsStill(t *testing.T) {
	b := newBench(t)
	defer b.show("a")()
	if err := b.s.SetRule("a", Rule{Still: 10 * time.Second, Changes: NormalChanges}); err != nil {
		t.Fatal(err)
	}
	b.pass(time.Minute) // still for long before it begins; that does not count
	b.send("a", 50)
	id := b.start("a")
	for i := range 30 {
		b.pass(time.Second)
		b.send("a", float64(50+i%2*50))
	}
	if b.row(id).State != Running {
		t.Fatal("it stopped while the picture moved")
	}
	for range 9 {
		b.pass(time.Second)
		b.send("a", 100)
	}
	if v := b.s.View("a").Camera; v.Still != 9*time.Second || v.Running == nil {
		t.Errorf("still for %v", v.Still)
	}
	b.pass(time.Second)
	b.until("it stops", func() bool { return b.row(id).State == Finished })
	if d := b.row(id); d.Reason != StillFor || d.EndedAt.Sub(d.StartedAt) != 40*time.Second {
		t.Errorf("%+v", d)
	}
}

func TestRecordingOutlivesAGap(t *testing.T) {
	b := newBench(t)
	hide := b.show("a")
	defer hide()
	id := b.start("a")
	first := b.device("a")
	first.broken <- errors.New("the pictures stopped")
	b.until("it is noticed", func() bool { return b.s.View("a").Camera.Problem != "" })
	b.plugged(b.sources("b"))
	if v := b.s.View("a"); v.Camera.Here || len(v.Devices) != 2 {
		t.Errorf("a device that is recorded stays in the list: %+v", v.Devices)
	}
	b.pass(20 * time.Second)
	b.plugged(b.sources("a", "b"))
	b.until("it opens again", func() bool { return b.device("a") != first })
	b.send("a", 70)
	if b.row(id).State != Running {
		t.Error("the recording ended")
	}
	if n, _ := b.tapes[0].count(); n != 1 {
		t.Errorf("%d frames after the gap", n)
	}
	b.device("a").broken <- errors.New("gone for good")
	b.pass(goneAfter)
	b.until("it stops", func() bool { return b.row(id).Reason == Gone })
}

func TestOtherEnds(t *testing.T) {
	b := newBench(t)
	defer b.show("a")()
	id := b.start("a")
	b.mu.Lock()
	b.free = minFree - 1
	b.mu.Unlock()
	b.pass(time.Second)
	b.until("it stops", func() bool { return b.row(id).Reason == DiskFull })
	if _, err := b.s.Start("a", "x"); !kernel.Is(err, kernel.Exhausted) {
		t.Errorf("start on a full disk: %v", err)
	}
	b.mu.Lock()
	b.free = minFree
	b.mu.Unlock()
	b.until("it is over", func() bool { return b.s.View("a").Camera.Running == nil })
	b.send("a", 50)
	id = b.start("a")
	close(b.tapes[1].failed)
	b.pass(time.Second)
	b.until("it stops", func() bool { return b.row(id).Reason == Failure })
}

func TestDeviceThatCannotBeOpened(t *testing.T) {
	b := newBench(t)
	b.mu.Lock()
	b.fails = errors.New("another program is using the device")
	b.mu.Unlock()
	hide, err := b.s.Show("a")
	if err != nil {
		t.Fatal(err)
	}
	defer hide()
	b.until("the page learns why", func() bool { return b.s.View("a").Camera.Problem == "another program is using the device" })
	b.mu.Lock()
	b.fails = nil
	b.mu.Unlock()
	b.pass(retryAfter)
	b.until("it is tried again", func() bool { return b.device("a") != nil })
	b.until("the device is there", func() bool {
		b.pass(time.Second)
		return b.s.View("a").Camera.Problem != "another program is using the device"
	})
	for range 4 {
		b.pass(time.Second)
	}
	if p := b.s.View("a").Camera.Problem; p == "" || p[:10] != "no picture" {
		t.Errorf("without a signal: %q", p)
	}
}

func TestServiceInterruptsWhatWasLeft(t *testing.T) {
	old := Data{ID: uuid.NewV7(), Version: 4, Name: "old", State: Running, StartedAt: start.Add(-time.Hour)}
	b := newBench(t, old)
	if d := b.row(old.ID); d.State != Interrupted || d.Version != 5 || !d.EndedAt.Equal(start.Add(-time.Minute)) {
		t.Errorf("%+v", d)
	}
}

func TestDevicesAreSorted(t *testing.T) {
	b := newBench(t)
	v := b.s.View("")
	if v.Camera != nil || !slices.Equal([]string{v.Devices[0].Name, v.Devices[1].Name}, []string{"Camera", "Grabber"}) {
		t.Errorf("%+v", v)
	}
}
