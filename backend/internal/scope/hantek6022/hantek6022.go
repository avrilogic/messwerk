// Package hantek6022 drives the USB oscilloscope Hantek DSO-6022BL with the
// free firmware fx2lafw of the sigrok project. The oscilloscope has no memory
// for a program of its own, so it gets one after every plugging in.
package hantek6022

import (
	"context"
	"errors"
	"slices"
	"time"

	"messwerk/internal/platform/fx2"
	"messwerk/internal/platform/usbfs"
	"messwerk/internal/scope"
)

const (
	epIn = 0x86

	// Requests of the firmware.
	setRange1   = 0xe0
	setRange2   = 0xe1
	setRate     = 0xe2
	start       = 0xe3
	setChannels = 0xe4

	controlTimeout = time.Second

	packet = 512
	// settle are the first bytes after a start, which still belong to before.
	settle = 2048
	// frameEvery keeps the pictures to 25 a second.
	frameEvery = 40 * time.Millisecond
	// tries, because a setting can leave an empty packet behind that ends a
	// read too early.
	tries = 4
)

var rates = map[int]byte{
	30e6: 30, 24e6: 24, 16e6: 16, 12e6: 12, 8e6: 8, 4e6: 4, 2e6: 2, 1e6: 1, 500e3: 50, 200e3: 20, 100e3: 10,
}

// bare is the oscilloscope without firmware, booted with it.
func bare(d usbfs.Info) bool {
	return (d.Vendor == 0x04b4 || d.Vendor == 0x04b5) && d.Product == 0x602a
}

func booted(d usbfs.Info) bool {
	return d.Vendor == 0x1d50 && d.Product == 0x608e && d.Revision == 0x0003
}

// analyzing is the same box with its button set to logic analyzer.
func analyzing(d usbfs.Info) bool { return d.Vendor == 0x0925 && d.Product == 0x3881 }

func away(list []usbfs.Info) string {
	if slices.ContainsFunc(list, analyzing) {
		return "The device is switched to logic analyzer. Press its button H/P in and plug it in again."
	}
	return "The oscilloscope is not plugged in."
}

// Scope implements scope.Device.
type Scope struct {
	link fx2.Link
	dev  *usbfs.Device // while link.Use holds it
	last time.Time
}

var _ scope.Device = (*Scope)(nil)

// New returns an oscilloscope that Run connects. firmware is the file with
// fx2lafw for the DSO-6022BL.
func New(firmware string) *Scope {
	return &Scope{link: fx2.Link{Name: "oscilloscope", Firmware: firmware, Bare: bare, Booted: booted, Away: away}}
}

// Run implements scope.Device.
func (s *Scope) Run(ctx context.Context, status func(scope.Status)) {
	s.link.Run(ctx, func(problem string) { status(scope.Status{Ready: problem == "", Problem: problem}) })
}

func (s *Scope) use(ctx context.Context, do func() error) error {
	return s.link.Use(ctx, func(dev *usbfs.Device) error {
		s.dev = dev
		return do()
	})
}

func (s *Scope) set(request, value byte) error {
	return s.dev.Control(fx2.VendorOut, request, 0, 0, []byte{value}, controlTimeout)
}

// prepare sends the settings. Every one of them stops the sampling.
func (s *Scope) prepare(p scope.Plan) error {
	channels := byte(1)
	if p.Both {
		channels = 2
	}
	for _, c := range [][2]byte{
		{setChannels, channels}, {setRange1, byte(p.Ranges[0])}, {setRange2, byte(p.Ranges[1])}, {setRate, rates[p.Rate]},
	} {
		if err := s.set(c[0], c[1]); err != nil {
			return err
		}
	}
	return s.dev.ClearHalt(epIn)
}

// Capture implements scope.Device.
func (s *Scope) Capture(ctx context.Context, p scope.Plan) (x scope.Samples, err error) {
	err = s.use(ctx, func() error {
		fx2.Pause(ctx, time.Until(s.last.Add(frameEvery)))
		s.last = time.Now()
		for range tries {
			var b []byte
			if b, err = s.block(ctx, p); err != nil || ctx.Err() != nil {
				return errors.Join(err, ctx.Err())
			}
			if b != nil {
				x = split(p, b)
				return nil
			}
		}
		return errors.New("the oscilloscope sends nothing")
	})
	return x, err
}

func width(p scope.Plan) int {
	if p.Both {
		return 2
	}
	return 1
}

// block takes one block in a single read, which the computer the device hangs
// on fills at full speed. It returns nil if the read ended too early.
func (s *Scope) block(ctx context.Context, p scope.Plan) ([]byte, error) {
	if err := s.prepare(p); err != nil {
		return nil, err
	}
	size := (settle + p.Samples*width(p) + packet - 1) / packet * packet
	// The small reads take the empty packets, or else the first samples.
	q, err := s.dev.Queue(epIn, packet, packet, size)
	if err != nil {
		return nil, err
	}
	defer q.Close()
	if err := s.set(start, 1); err != nil {
		return nil, err
	}
	defer func() { _ = s.set(start, 0) }()
	takes := time.Duration(float64(size) / float64(width(p)) / float64(p.Rate) * float64(time.Second))
	for range 2 {
		if _, err := q.Next(ctx, takes+time.Second); err != nil {
			return nil, early(err)
		}
	}
	b, err := q.Next(ctx, takes+2*time.Second)
	if err != nil || len(b) < size {
		return nil, early(err)
	}
	return slices.Clone(b[settle : settle+p.Samples*width(p)]), nil
}

// early takes a missing answer for a read that ended too early; it is tried
// again a few times.
func early(err error) error {
	if errors.Is(err, usbfs.ErrTimeout) {
		return nil
	}
	return err
}

// split separates the channels, whose samples take turns.
func split(p scope.Plan, b []byte) scope.Samples {
	x := scope.Samples{Rate: p.Rate}
	if !p.Both {
		x.Data[0] = b
		return x
	}
	x.Data[0], x.Data[1] = make([]byte, len(b)/2), make([]byte, len(b)/2)
	for i := range x.Data[0] {
		x.Data[0][i], x.Data[1][i] = b[2*i], b[2*i+1]
	}
	return x
}

// Roll implements scope.Device.
func (s *Scope) Roll(ctx context.Context, p scope.Plan, piece func(scope.Samples)) error {
	return s.use(ctx, func() error {
		if err := s.prepare(p); err != nil {
			return err
		}
		// A piece every twentieth of a second, and enough of them waiting to
		// bridge a moment without network.
		size := max(p.Rate/20/packet, 1) * packet * width(p)
		q, err := s.dev.Queue(epIn, slices.Repeat([]int{size}, 10)...)
		if err != nil {
			return err
		}
		defer q.Close()
		if err := s.set(start, 1); err != nil {
			return err
		}
		defer func() { _ = s.set(start, 0) }()
		skip := settle
		for {
			b, err := q.Next(ctx, 3*time.Second)
			if err != nil {
				return err
			}
			b = b[:len(b)/width(p)*width(p)]
			n := min(skip, len(b))
			skip -= n
			if len(b) > n {
				piece(split(p, slices.Clone(b[n:])))
			}
			if err := q.Again(); err != nil {
				return err
			}
		}
	})
}
