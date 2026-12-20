package logic_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"messwerk/internal/logic"
	"messwerk/internal/logic/demo"
)

// device sends what a test gives it.
type device struct {
	streams [][][]byte // of every stream its pieces
	err     error      // after the last piece
	used    atomic.Int32
	plan    logic.Plan
}

func (d *device) Run(ctx context.Context, status func(logic.Status)) {
	status(logic.Status{Ready: true})
	<-ctx.Done()
}

func (d *device) Stream(ctx context.Context, p logic.Plan, piece func([]byte) bool) error {
	n := int(d.used.Add(1)) - 1
	d.plan = p
	if n < len(d.streams) {
		for _, b := range d.streams[n] {
			if !piece(b) {
				return nil
			}
		}
	}
	if d.err != nil {
		return d.err
	}
	<-ctx.Done()
	return ctx.Err()
}

func with(t *testing.T, d logic.Device, test func(s *logic.Service)) {
	synctest.Test(t, func(t *testing.T) {
		ctx, end := context.WithCancel(t.Context())
		s := logic.NewService(d, time.Now)
		over := make(chan struct{})
		go func() { s.Run(ctx); close(over) }()
		synctest.Wait()
		test(s)
		end()
		<-over
	})
}

// samples repeats levels, a count after every level.
func samples(pairs ...int) []byte {
	var b []byte
	for i := 0; i < len(pairs); i += 2 {
		for range pairs[i+1] {
			b = append(b, byte(pairs[i]))
		}
	}
	return b
}

func TestCaptureAtOnce(t *testing.T) {
	d := &device{streams: [][][]byte{{samples(0, 60, 1, 40), samples(1, 10, 0, 500)}}}
	with(t, d, func(s *logic.Service) {
		if err := s.Start(logic.Settings{Channels: 1, Rate: 1e6, Length: 200 * time.Microsecond}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		v := s.View()
		if v.State != logic.Idle || v.Capture == nil || v.Capture.Samples != 200 || v.Capture.Cut || v.Capture.Trigger != nil {
			t.Fatalf("%+v", v)
		}
		w, _ := v.Capture.Wave(0, 0)
		if len(w.Edges) != 2 || w.Edges[0] != 60 || w.Edges[1] != 110 {
			t.Errorf("edges %v", w.Edges)
		}
		if d.plan.Samples != 200 {
			t.Errorf("asked for %d samples", d.plan.Samples)
		}
		if _, err := s.Capture(7); err == nil {
			t.Error("returned a capture that never was")
		}
	})
}

func TestTrigger(t *testing.T) {
	// Channel 1 falls at 2000 of the second stream; the first one broke off.
	d := &device{err: logic.ErrOverrun, streams: [][][]byte{{samples(3, 700)}, {samples(3, 900, 2, 50, 3, 1050), samples(1, 300, 0, 900)}}}
	with(t, d, func(s *logic.Service) {
		set := logic.Settings{Channels: 3, Rate: 1e6, Length: time.Millisecond, Trigger: logic.Trigger{Edge: logic.Falling, Channel: 1}, Before: 0.2}
		if err := s.Start(set); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		c, err := s.Capture(0)
		if err != nil {
			t.Fatal(err)
		}
		if c.Samples != 1000 || c.Trigger == nil || *c.Trigger != 200 || c.Cut {
			t.Fatalf("%+v", c)
		}
		w, _ := c.Wave(0, 0)
		if !w.First || len(w.Edges) != 1 || w.Edges[0] != 500 {
			t.Errorf("channel 0: %+v", w)
		}
		if c.Seconds(200) != 0 || c.Sample(0) != 200 {
			t.Error("time does not start at the trigger")
		}
	})
}

func TestTooSlowAConnection(t *testing.T) {
	with(t, &device{err: logic.ErrOverrun, streams: [][][]byte{{samples(0, 500)}}}, func(s *logic.Service) {
		_ = s.Start(logic.Settings{Channels: 1, Rate: 1e6, Length: time.Millisecond})
		synctest.Wait()
		if c, err := s.Capture(0); err != nil || !c.Cut || c.Samples != 500 {
			t.Errorf("%+v %v", c, err)
		}
	})
	with(t, &device{err: errors.New("boom")}, func(s *logic.Service) {
		_ = s.Start(logic.Settings{Channels: 1, Rate: 1e6, Length: time.Millisecond, Trigger: logic.Trigger{Edge: logic.Rising}})
		synctest.Wait()
		if v := s.View(); v.Problem == "" || v.State != logic.Idle || v.Capture != nil {
			t.Errorf("%+v", v)
		}
	})
}

func TestStop(t *testing.T) {
	with(t, &device{streams: [][][]byte{{samples(0, 300)}, {samples(0, 300)}}}, func(s *logic.Service) {
		set := logic.Settings{Channels: 1, Rate: 1e6, Length: time.Millisecond}
		_ = s.Start(set)
		synctest.Wait()
		if s.View().State != logic.Taking || s.Start(set) == nil {
			t.Fatal("two captures at once")
		}
		s.Stop()
		synctest.Wait()
		if v := s.View(); v.State != logic.Idle || v.Capture == nil || v.Capture.Samples != 300 || v.Capture.Cut {
			t.Errorf("%+v", v)
		}
		set.Trigger.Edge = logic.Rising
		_ = s.Start(set)
		synctest.Wait()
		if s.View().State != logic.Waiting {
			t.Error("does not wait")
		}
		s.Stop()
		synctest.Wait()
		if v := s.View(); v.State != logic.Idle || v.Capture.Number != 1 {
			t.Errorf("after waiting: %+v", v)
		}
	})
}

// The simulated one, decoded all the way.
func TestDemo(t *testing.T) {
	with(t, demo.New(), func(s *logic.Service) {
		if err := s.Start(logic.Settings{Channels: 0xff, Rate: 8e6, Length: 40 * time.Millisecond}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		c, err := s.Capture(0)
		if err != nil {
			t.Fatal(err)
		}
		text := func(words []logic.Word) (s string) {
			for _, w := range words {
				s += string(rune(w.Value))
			}
			return s
		}
		list, found, err := logic.UART{Channel: 2, Bits: 8, Parity: logic.NoParity}.Decode(c)
		if err != nil || found.Baud != 115200 || len(list) != 2 || text(list[0].Words[0]) != "messwerk: 3.284 V\r\n" {
			t.Errorf("UART: %v %v %+v", err, found, list)
		}
		list, _, err = logic.I2C{Clock: 0, Data: 1}.Decode(c)
		if err != nil || len(list) != 8 || list[0].Words[0][0].Value != 0x78 || text(list[2].Words[0][1:]) != "messwerk" || !list[2].Repeated || !list[3].Words[0][0].Refused {
			t.Errorf("I²C: %v %+v", err, list)
		}
		cs, out, in := 3, 5, 6
		list, _, err = logic.SPI{Clock: 4, Out: &out, In: &in, Select: &cs, Bits: 8}.Decode(c)
		if err != nil || len(list) != 4 || list[0].Words[0][0].Value != 0x9f || list[0].Words[1][1].Value != 0xef || text(list[1].Words[1][4:]) != "boot" {
			t.Errorf("SPI: %v %+v", err, list)
		}
	})
}
