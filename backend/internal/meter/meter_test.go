package meter_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"messwerk/internal/kernel"
	"messwerk/internal/meter"
)

var start = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func TestRecording(t *testing.T) {
	id := uuid.NewV7()
	for name, ok := range map[string]bool{"": false, "  ": false, "a": true, strings.Repeat("ä", 120): true, strings.Repeat("a", 121): false} {
		if _, err := meter.NewRecording(id, name, meter.Ohm, start); (err == nil) != ok {
			t.Errorf("name of %d: %v", len(name), err)
		}
	}
	r, err := meter.NewRecording(id, " a ", meter.Ohm, start)
	if err != nil || r.Data().Name != "a" {
		t.Fatalf("%+v %v", r, err)
	}
	if !r.Takes(meter.Reading{At: start, Function: meter.Ohm}) || r.Takes(meter.Reading{At: start, Function: meter.VoltDC}) || r.Takes(meter.Reading{At: start.Add(-1), Function: meter.Ohm}) {
		t.Error("it takes its own function from its start on")
	}
	if err := r.CheckDelete(); !kernel.Is(err, kernel.Precondition) {
		t.Errorf("delete while it runs: %v", err)
	}
	if err := r.Stop(start.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if r.Takes(meter.Reading{At: start, Function: meter.Ohm}) {
		t.Error("it takes nothing after its end")
	}
	for name, err := range map[string]error{"stop": r.Stop(start), "interrupt": r.Interrupt(start)} {
		if !kernel.Is(err, kernel.Precondition) {
			t.Errorf("%s after the end: %v", name, err)
		}
	}
	if err := r.CheckDelete(); err != nil {
		t.Error(err)
	}
	if err := r.Rename("b"); err != nil || r.Data().Name != "b" {
		t.Error("rename after the end")
	}
}

// device hands readings over when the test says so.
type device struct {
	status   func(meter.Status)
	reading  func(meter.Reading)
	selected string
	relative bool
	ready    chan struct{}
}

func (d *device) Run(ctx context.Context, status func(meter.Status), reading func(meter.Reading)) {
	d.status, d.reading = status, reading
	status(meter.Status{Ready: true})
	close(d.ready)
	<-ctx.Done()
}

func (d *device) Select(_ context.Context, f meter.Function, rang string) error {
	d.selected = string(f) + " " + rang
	return nil
}

func (d *device) Relative(_ context.Context, on bool) error { d.relative = on; return nil }

// store is the part of a store these tests need.
type store struct {
	meter.Store // what is not here must not be called
	mu          sync.Mutex
	rows        map[uuid.UUID]meter.Data
	points      map[uuid.UUID][]meter.Point
}

func (s *store) Insert(r *meter.Recording) error {
	s.rows[r.Data().ID] = r.Data()
	return nil
}

func (s *store) Get(id uuid.UUID) (*meter.Recording, error) {
	if d, ok := s.rows[id]; ok {
		return meter.Restore(d), nil
	}
	return nil, kernel.Fail(kernel.NotFound, "no")
}

func (s *store) Save(r *meter.Recording) (*meter.Recording, error) {
	d := r.Data()
	d.Version++
	s.rows[d.ID] = d
	return meter.Restore(d), nil
}

func (s *store) Append(id uuid.UUID, p meter.Point) error {
	s.points[id] = append(s.points[id], p)
	return nil
}

func (s *store) Unfinished() (list []meter.Unfinished, err error) {
	for _, d := range s.rows {
		if d.State == meter.Running {
			list = append(list, meter.Unfinished{Recording: meter.Restore(d), Last: start.Add(time.Hour)})
		}
	}
	return list, nil
}

func bench(t *testing.T, rows ...meter.Data) (*meter.Service, *device, *store) {
	t.Helper()
	d := &device{ready: make(chan struct{})}
	db := &store{rows: map[uuid.UUID]meter.Data{}, points: map[uuid.UUID][]meter.Point{}}
	for _, r := range rows {
		db.rows[r.ID] = r
	}
	now := start
	s := &meter.Service{Device: d, Store: db, NewID: uuid.NewV7, Now: func() time.Time { now = now.Add(time.Second); return now }}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	<-d.ready
	return s, d, db
}

func TestView(t *testing.T) {
	s, d, _ := bench(t)
	ch, end := s.Watch()
	defer end()
	d.reading(meter.Reading{Function: meter.VoltDC, Text: "1.0", Value: 1})
	select {
	case <-ch:
	default:
		t.Error("nobody told the watcher")
	}
	d.reading(meter.Reading{Function: meter.VoltDC, Text: "2.0", Value: 2})
	if v := s.View(); v.Reading == nil || v.Reading.Text != "2.0" || v.Reading.At.IsZero() || len(s.History()) != 2 {
		t.Errorf("%+v, %v", v, s.History())
	}
	// Volts and ohms do not belong into one curve.
	d.reading(meter.Reading{Function: meter.Ohm, Overload: true})
	if h := s.History(); len(h) != 1 || !h[0].Overload {
		t.Errorf("history after the change: %v", h)
	}
	d.status(meter.Status{Problem: "gone"})
	if v := s.View(); v.Reading != nil || v.Status.Problem != "gone" {
		t.Errorf("without the meter: %+v", v)
	}
	// Back with the same function, the curve goes on.
	d.reading(meter.Reading{Function: meter.Ohm})
	if len(s.History()) != 2 {
		t.Errorf("history after the break: %v", s.History())
	}
}

func TestSelect(t *testing.T) {
	ctx := context.Background()
	s, d, _ := bench(t)
	for _, c := range []struct {
		f    meter.Function
		rang string
		ok   bool
	}{{meter.Ohm, "", true}, {meter.VoltDC, "60 mV", true}, {meter.VoltDC, "60 Ω", false}, {meter.Diode, "6 V", false}, {"weight", "", false}} {
		d.selected = ""
		err := s.Select(ctx, c.f, c.rang)
		if c.ok != (err == nil) || c.ok != (d.selected == string(c.f)+" "+c.rang) || !c.ok && !kernel.Is(err, kernel.Invalid) {
			t.Errorf("%s %s: %v, the meter got %q", c.f, c.rang, err, d.selected)
		}
	}
}

func TestRecordingOfTheLiveMeter(t *testing.T) {
	ctx := context.Background()
	s, d, db := bench(t)
	if _, err := s.Start("x"); !kernel.Is(err, kernel.Precondition) {
		t.Errorf("start without a reading: %v", err)
	}
	d.reading(meter.Reading{Function: meter.VoltDC, Value: 1})
	r, err := s.Start("battery")
	if err != nil {
		t.Fatal(err)
	}
	id := r.Data().ID
	d.reading(meter.Reading{Function: meter.VoltDC, Value: 2})
	d.reading(meter.Reading{Function: meter.Ohm, Value: 3}) // somebody at the meter itself
	d.reading(meter.Reading{Function: meter.VoltDC, Value: 4})

	if v := s.View().Running; v == nil || v.Name != "battery" || v.Points != 2 {
		t.Errorf("what I see: %+v", v)
	}
	if err := s.Select(ctx, meter.Ohm, ""); !kernel.Is(err, kernel.Precondition) {
		t.Errorf("another function while recording: %v", err)
	}
	if err := s.Select(ctx, meter.VoltDC, "6 V"); err != nil {
		t.Errorf("another range while recording: %v", err)
	}
	if err := s.Relative(ctx, true); !kernel.Is(err, kernel.Precondition) {
		t.Errorf("relative while recording: %v", err)
	}
	if err := s.Delete(id, 1); !kernel.Is(err, kernel.Precondition) {
		t.Errorf("delete while it runs: %v", err)
	}
	if r, err := s.Rename(id, 1, "car"); err != nil || s.View().Running.Name != "car" || r.Data().Version != 2 {
		t.Errorf("rename while it runs: %v", err)
	}
	if _, err := s.Stop(id); err != nil || s.View().Running != nil {
		t.Errorf("stop: %v", err)
	}
	d.reading(meter.Reading{Function: meter.VoltDC, Value: 5})
	if p := db.points[id]; len(p) != 2 || p[0].Value != 2 || p[1].Value != 4 {
		t.Errorf("points: %v", p)
	}
	if _, err := s.Rename(id, 2, "late"); !kernel.Is(err, kernel.Conflict) {
		t.Errorf("rename of an old version: %v", err)
	}
}

func TestStopOfTheServiceInterruptsARecording(t *testing.T) {
	old := meter.Data{ID: uuid.NewV7(), Version: 1, Name: "old", Function: meter.Ohm, State: meter.Running, StartedAt: start}
	_, _, db := bench(t, old)
	if d := db.rows[old.ID]; d.State != meter.Interrupted || !d.EndedAt.Equal(start.Add(time.Hour)) {
		t.Errorf("%+v", d)
	}
}
