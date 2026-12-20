// Package fx2lafw drives logic analyzers that are little more than Cypress'
// chip FX2, with the free firmware of that name by the sigrok project: the
// Hantek DSO-6022BL with its button switched to logic analyzer, and the many
// copies of the first Saleae Logic.
package fx2lafw

import (
	"context"
	"errors"
	"slices"
	"time"

	"messwerk/internal/logic"
	"messwerk/internal/platform/fx2"
	"messwerk/internal/platform/usbfs"
)

const (
	epIn  = 0x82
	start = 0xb1

	// Flags of a start.
	wide       = 1 << 5
	clock48MHz = 1 << 6

	controlTimeout = time.Second
	packet         = 512
	// The chip itself has next to no memory. So reads wait at the computer
	// the device hangs on; they bridge what the network cannot carry at once.
	maxPiece  = 64 << 10
	maxPieces = 128
	// late is how long a piece may take longer than it should.
	late = 500 * time.Millisecond
)

// bare is the device without this firmware: as the copies of the Saleae Logic
// report, and the bare chip.
func bare(d usbfs.Info) bool {
	return d.Vendor == 0x0925 && d.Product == 0x3881 || d.Vendor == 0x04b4 && d.Product == 0x8613
}

// booted is the firmware for 16 channels, or for 8, which other programs load.
func booted(d usbfs.Info) bool {
	return d.Vendor == 0x1d50 && (d.Product == 0x608d || d.Product == 0x608c)
}

// measuring is a DSO-6022BL that is switched to oscilloscope.
func measuring(d usbfs.Info) bool {
	return (d.Vendor == 0x04b4 || d.Vendor == 0x04b5) && d.Product == 0x602a || d.Vendor == 0x1d50 && d.Product == 0x608e
}

func away(list []usbfs.Info) string {
	if slices.ContainsFunc(list, measuring) {
		return "The DSO-6022BL is switched to oscilloscope. Press its button H/P so that it stands out, and plug it in again."
	}
	return "The logic analyzer is not plugged in."
}

// Analyzer implements logic.Device.
type Analyzer struct {
	link fx2.Link
	// rest is when the chip has noticed that nobody reads any more.
	rest time.Time
}

var _ logic.Device = (*Analyzer)(nil)

// New returns a logic analyzer that Run connects. firmware is the file with
// fx2lafw for 16 channels.
func New(firmware string) *Analyzer {
	return &Analyzer{link: fx2.Link{Name: "logic analyzer", Firmware: firmware, Bare: bare, Booted: booted, Away: away}}
}

// Run implements logic.Device.
func (a *Analyzer) Run(ctx context.Context, status func(logic.Status)) {
	a.link.Run(ctx, func(problem string) { status(logic.Status{Ready: problem == "", Problem: problem}) })
}

// order is what the firmware wants to know at the start: flags and how many
// ticks of its clock to wait between two samples, high byte first.
func order(p logic.Plan) ([]byte, error) {
	flags, wait := byte(clock48MHz), 48e6/p.Rate-1
	if 48_000_000%p.Rate != 0 || wait >= 6*256 {
		flags, wait = 0, 30e6/p.Rate-1
		if 30_000_000%p.Rate != 0 || wait >= 6*256 {
			return nil, errors.New("the logic analyzer does not have this speed")
		}
	}
	if p.Wide {
		flags |= wide
	}
	return []byte{flags, byte(wait >> 8), byte(wait)}, nil
}

// sizes of the reads that wait at any time: short enough for a fluent
// display, and no more than needed.
func sizes(p logic.Plan) []int {
	width := 1
	if p.Wide {
		width = 2
	}
	piece := min(max(p.Rate*width/50/packet, 1)*packet, maxPiece)
	count := maxPieces
	if p.Samples > 0 {
		count = min(p.Samples*width/piece+1, maxPieces)
	}
	return slices.Repeat([]int{piece}, count)
}

// Stream implements logic.Device.
func (a *Analyzer) Stream(ctx context.Context, p logic.Plan, piece func([]byte) bool) error {
	first, err := order(p)
	if err != nil {
		return err
	}
	width := 1
	if p.Wide {
		width = 2
	}
	perSecond := float64(p.Rate * width)
	overrun := false
	err = a.link.Use(ctx, func(dev *usbfs.Device) error {
		fx2.Pause(ctx, time.Until(a.rest))
		list := sizes(p)
		q, err := dev.Queue(epIn, list...)
		if err != nil {
			return err
		}
		defer func() {
			q.Close()
			// It stops by itself when its four packets are full.
			a.rest = time.Now().Add(time.Duration(5*packet/perSecond*float64(time.Second)) + 20*time.Millisecond)
		}()
		if err := dev.Control(fx2.VendorOut, start, 0, 0, first, controlTimeout); err != nil {
			return err
		}
		takes := time.Duration(float64(list[0]) / perSecond * float64(time.Second))
		for {
			b, err := q.Next(ctx, takes+late)
			switch {
			case ctx.Err() != nil:
				return ctx.Err()
			case errors.Is(err, usbfs.ErrTimeout), err == nil && len(b) == 0:
				overrun = true // the device is fine
				return nil
			case err != nil:
				return err
			}
			if !piece(b) {
				return nil
			}
			if err := q.Again(); err != nil {
				return err
			}
		}
	})
	if overrun {
		return logic.ErrOverrun
	}
	return err
}
