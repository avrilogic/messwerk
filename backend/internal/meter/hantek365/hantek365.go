package hantek365

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"messwerk/internal/kernel"
	"messwerk/internal/meter"
	"messwerk/internal/platform/usbfs"
)

const (
	vendor, product = 0x0483, 0x5722

	epIn, epOut = 0x81, 0x02

	// The meter measures twice a second; asking more often costs nothing and
	// shows a value sooner.
	pollEvery = 120 * time.Millisecond
	timeout   = 800 * time.Millisecond
	lookEvery = 2 * time.Second
)

// codes are what selects a function. For voltage and current the following
// numbers are its ranges in order, if sent one after the other.
var codes = map[meter.Function]byte{
	meter.VoltDC: 0xa0, meter.VoltAC: 0xb0,
	meter.MilliampDC: 0xc0, meter.MilliampAC: 0xd0,
	meter.AmpDC: 0xc3, meter.AmpAC: 0xd3,
	meter.Ohm: 0xe0, meter.Diode: 0xf0, meter.Capacitance: 0xf1, meter.Continuity: 0xf2, meter.Temperature: 0xf5,
}

const (
	codeRelative   = 0xf3
	codeFahrenheit = 0xf6
)

// Meter implements meter.Device.
type Meter struct{ jobs chan job }

type job struct {
	do   func(*session) error
	done chan error
}

// New returns a meter that Run connects.
func New() *Meter { return &Meter{jobs: make(chan job)} }

var _ meter.Device = (*Meter)(nil)

func away() error {
	return kernel.Fail(kernel.Precondition, "the multimeter is not connected")
}

// Run looks for the meter and reads it until ctx ends.
func (m *Meter) Run(ctx context.Context, status func(meter.Status), reading func(meter.Reading)) {
	last := ""
	say := func(problem string) {
		if problem != last {
			slog.Info("multimeter", "problem", problem)
			last = problem
		}
		status(meter.Status{Problem: problem})
	}
	for ctx.Err() == nil {
		dev, err := open()
		if err != nil {
			say(err.Error())
			m.refuse(ctx, lookEvery)
			continue
		}
		slog.Info("multimeter connected")
		last = ""
		status(meter.Status{Ready: true})
		s := &session{dev: dev, report: reading}
		s.drain()
		err = m.serve(ctx, s)
		dev.Close()
		if ctx.Err() == nil {
			say("The connection to the multimeter was lost: " + err.Error() + ".")
		}
	}
}

func open() (*usbfs.Device, error) {
	list, err := usbfs.List()
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(list, func(d usbfs.Info) bool { return d.Vendor == vendor && d.Product == product })
	if i < 0 {
		return nil, errors.New("The multimeter is not plugged in.")
	}
	dev, err := usbfs.Open(list[i].Path, 0)
	if err != nil {
		return nil, fmt.Errorf("The multimeter cannot be opened: %w.", err)
	}
	return dev, nil
}

// refuse answers every job with "away" for a while.
func (m *Meter) refuse(ctx context.Context, d time.Duration) {
	wait := time.NewTimer(d)
	defer wait.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-wait.C:
			return
		case j := <-m.jobs:
			j.done <- away()
		}
	}
}

func (m *Meter) serve(ctx context.Context, s *session) error {
	tick := time.NewTicker(pollEvery)
	defer tick.Stop()
	silent := 0
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case j := <-m.jobs:
			err := j.do(s)
			j.done <- err
			if err != nil && !isRefusal(err) {
				return err
			}
		case <-tick.C:
			_, err := s.poll()
			if errors.Is(err, usbfs.ErrTimeout) && silent < 3 {
				silent++
				continue
			}
			if err != nil {
				return err
			}
			silent = 0
		}
	}
}

func isRefusal(err error) bool {
	var refusal *kernel.Error
	return errors.As(err, &refusal)
}

func (m *Meter) ask(ctx context.Context, do func(*session) error) error {
	j := job{do, make(chan error, 1)}
	select {
	case m.jobs <- j:
	case <-ctx.Done():
		return ctx.Err()
	}
	// Once begun it is finished, so the meter is not left between two ranges.
	err := <-j.done
	if err != nil && !isRefusal(err) {
		slog.Warn("multimeter", "err", err)
		return kernel.Fail(kernel.Precondition, "the connection to the multimeter was lost; try again in a moment")
	}
	return err
}

// Select implements meter.Device.
func (m *Meter) Select(ctx context.Context, f meter.Function, rang string) error {
	return m.ask(ctx, func(s *session) error { return s.choose(f, rang) })
}

// Relative implements meter.Device.
func (m *Meter) Relative(ctx context.Context, on bool) error {
	return m.ask(ctx, func(s *session) error { return s.relative(on) })
}

// session is one connection to the meter.
type session struct {
	dev    link
	report func(meter.Reading)
	// last is how the previous reading was taken. Right after a change the
	// meter combines old digits with a new unit, so a reading counts only if
	// the one before was taken the same way.
	last manner
	// quiet is until when the digits still settle after a change.
	quiet time.Time
}

type manner struct {
	function       meter.Function
	rang           string
	auto, relative bool
}

// link is the part of usbfs.Device the meter needs.
type link interface {
	Bulk(endpoint uint8, data []byte, timeout time.Duration) (int, error)
}

const (
	accepted = 0xdd
	// settleTime is how long the digits run after a change.
	settleTime = 1300 * time.Millisecond
	// settleTemperature is the same for the much slower temperature.
	settleTemperature = 2500 * time.Millisecond
	pressGap          = 100 * time.Millisecond
)

func (s *session) send(request ...byte) error {
	_, err := s.dev.Bulk(epOut, request, timeout)
	return err
}

func (s *session) receive(wait time.Duration) ([]byte, error) {
	answer := make([]byte, 64)
	n, err := s.dev.Bulk(epIn, answer, wait)
	return answer[:n], err
}

// drain throws away what somebody before us has asked for.
func (s *session) drain() {
	for range 5 {
		if _, err := s.receive(pressGap); err != nil {
			return
		}
	}
}

// poll asks for a reading. It returns nil if there is no new one (the meter
// says 0xaa) or if the meter is changing.
func (s *session) poll() (*meter.Reading, error) {
	if err := s.send(0x01, 0x0f); err != nil {
		return nil, err
	}
	answer, err := s.receive(timeout)
	if err != nil {
		return nil, err
	}
	r, ok := decode(answer)
	if !ok {
		return nil, nil
	}
	now := manner{r.Function, r.Range, r.AutoRange, r.Relative}
	steady := now == s.last
	s.last = now
	if !steady {
		return nil, nil
	}
	if s.settled() {
		s.report(r)
	}
	return &r, nil
}

func (s *session) settled() bool { return time.Now().After(s.quiet) }

// press sends a code as if somebody pressed a button.
func (s *session) press(code byte) error {
	if err := s.send(0x03, code); err != nil {
		return err
	}
	for range 3 {
		// An answer to an earlier question may come first.
		answer, err := s.receive(timeout)
		if err != nil {
			return err
		}
		if len(answer) == 1 && answer[0] == accepted {
			s.last, s.quiet = manner{}, time.Now().Add(settleTime)
			time.Sleep(pressGap)
			return nil
		}
	}
	return kernel.Fail(kernel.Precondition, "the multimeter did not accept the change; try again")
}

// until reads until a reading fits.
func (s *session) until(d time.Duration, fits func(meter.Reading) bool) (bool, error) {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(60 * time.Millisecond) {
		r, err := s.poll()
		if err != nil {
			return false, err
		}
		if r != nil && fits(*r) {
			return true, nil
		}
	}
	return false, nil
}

// choose switches and waits until the first settled reading is out.
func (s *session) choose(f meter.Function, rang string) error {
	base := codes[f]
	if err := s.press(base); err != nil {
		return err
	}
	if rang == "" {
		if f == meter.Temperature {
			// Coming from some functions it only starts after a detour over
			// degrees Fahrenheit.
			for _, code := range []byte{codeFahrenheit, base} {
				if err := s.press(code); err != nil {
					return err
				}
			}
			s.quiet = time.Now().Add(settleTemperature)
		}
		ok, err := s.until(9*time.Second, func(r meter.Reading) bool {
			return s.settled() && r.Function == f && (r.AutoRange || r.Range == "")
		})
		if err == nil && !ok {
			err = kernel.Fail(kernel.Precondition, "the multimeter did not switch; try again")
		}
		return err
	}

	ranges := meter.Modes[slices.IndexFunc(meter.Modes, func(m meter.Mode) bool { return m.Function == f })].Ranges
	wanted := slices.Index(ranges, rang)
	// For voltage and current the codes after the base, sent in order, are the
	// ranges in order. For resistance every code means "next range", counted
	// from wherever automatic stood: one ends automatic, then we see where we
	// are. The meter loses a code now and then, so look and try again.
	var next []byte
	for i := range wanted + 1 {
		next = append(next, base+byte(i)+1)
	}
	if f == meter.Ohm {
		next = next[:1]
	}
	for range 4 {
		for _, code := range next {
			if err := s.press(code); err != nil {
				return err
			}
		}
		at := -1
		if _, err := s.until(3*time.Second, func(r meter.Reading) bool {
			if r.Function != f || r.AutoRange {
				return false
			}
			at = slices.Index(ranges, r.Range)
			return at >= 0 && (at != wanted || s.settled())
		}); err != nil {
			return err
		}
		switch {
		case at == wanted:
			return nil
		case f != meter.Ohm:
			if next[0] != base {
				next = slices.Insert(next, 0, base)
			}
		case at >= 0:
			next = slices.Repeat([]byte{base + 2}, (wanted-at+len(ranges))%len(ranges))
		}
	}
	return kernel.Fail(kernel.Precondition, "the multimeter did not reach the range %s; try again or use automatic", rang)
}

func (s *session) relative(on bool) error {
	var now *bool
	_, err := s.until(2*time.Second, func(r meter.Reading) bool { now = &r.Relative; return true })
	if err != nil {
		return err
	}
	if now != nil && *now == on {
		return nil
	}
	if err := s.press(codeRelative); err != nil {
		return err
	}
	ok, err := s.until(4*time.Second, func(r meter.Reading) bool { return s.settled() && r.Relative == on })
	if err == nil && !ok {
		err = kernel.Fail(kernel.Precondition, "this measurement cannot be relative")
	}
	return err
}
