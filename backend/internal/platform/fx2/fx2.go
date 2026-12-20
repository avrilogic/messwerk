// Package fx2 looks after an instrument that is built around Cypress' USB chip
// FX2. Such a chip has no memory for a program of its own, so it gets one into
// its RAM after every plugging in. Nothing is ever written to its EEPROM.
package fx2

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"sync"
	"time"

	"messwerk/internal/platform/usbfs"
)

const (
	// VendorOut is the type of a request to the firmware.
	VendorOut = 0x40

	// loadRAM is built into the chip; writing to cpuControl stops and starts
	// its processor.
	loadRAM    = 0xa0
	cpuControl = 0xe600

	controlTimeout = time.Second
	lookEvery      = 2 * time.Second
	// bootTime is how long the device may stay away with new firmware.
	bootTime = 10 * time.Second
)

// Link finds the instrument, loads its firmware and stays connected.
type Link struct {
	// Name as in "the oscilloscope".
	Name string
	// Firmware is the file for the chip's RAM.
	Firmware string
	// Bare is the instrument without this firmware, Booted with it.
	Bare, Booted func(usbfs.Info) bool
	// Away says what to do when neither is there.
	Away func([]usbfs.Info) string

	mu     sync.Mutex // held while the device works
	dev    *usbfs.Device
	broken chan struct{}
	loaded time.Time
}

// Run stays connected until ctx ends. status gets a problem in plain words, or
// nothing while the instrument is ready.
func (l *Link) Run(ctx context.Context, status func(problem string)) {
	l.mu.Lock()
	l.broken = make(chan struct{}, 1)
	l.mu.Unlock()
	last := ""
	say := func(problem string) {
		if problem != last {
			slog.Info("looking for "+l.Name, "problem", problem)
			last = problem
		}
		status(problem)
	}
	for ctx.Err() == nil {
		dev, path, err := l.open()
		if err != nil {
			say(err.Error())
			Pause(ctx, lookEvery/2)
			continue
		}
		slog.Info("connected", "device", l.Name)
		last = ""
		l.mu.Lock()
		l.dev = dev
		select { // what broke before does not count any more
		case <-l.broken:
		default:
		}
		l.mu.Unlock()
		status("")

		l.watch(ctx, path)
		l.mu.Lock()
		l.dev = nil
		dev.Close()
		l.mu.Unlock()
		if ctx.Err() == nil {
			say("The connection to the " + l.Name + " was lost.")
		}
	}
}

// watch returns when the device is gone or does not work any more.
func (l *Link) watch(ctx context.Context, path string) {
	tick := time.NewTicker(lookEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-l.broken:
			return
		case <-tick.C:
			list, err := usbfs.List()
			if err == nil && !slices.ContainsFunc(list, func(d usbfs.Info) bool { return d.Path == path && l.Booted(d) }) {
				return
			}
		}
	}
}

// Pause waits, but not longer than ctx.
func Pause(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

func (l *Link) open() (*usbfs.Device, string, error) {
	list, err := usbfs.List()
	if err != nil {
		return nil, "", err
	}
	if i := slices.IndexFunc(list, l.Booted); i >= 0 {
		dev, err := usbfs.Open(list[i].Path, 0)
		if err != nil {
			return nil, "", fmt.Errorf("The %s cannot be opened: %w.", l.Name, err)
		}
		return dev, list[i].Path, nil
	}
	booting := errors.New("The " + l.Name + " is getting its firmware.")
	i := slices.IndexFunc(list, l.Bare)
	if time.Since(l.loaded) < bootTime {
		return nil, "", booting
	}
	if i < 0 {
		return nil, "", errors.New(l.Away(list))
	}
	if err := l.load(list[i].Path); err != nil {
		return nil, "", err
	}
	l.loaded = time.Now()
	return nil, "", booting
}

// load writes the firmware into the chip's memory and starts it. The device
// then leaves the bus and comes back as another one.
func (l *Link) load(path string) error {
	firmware, err := os.ReadFile(l.Firmware)
	if err != nil {
		return fmt.Errorf("The %s needs its firmware, package sigrok-firmware-fx2lafw: %w.", l.Name, err)
	}
	dev, err := usbfs.Open(path, 0)
	if err != nil {
		return fmt.Errorf("The %s cannot be opened: %w.", l.Name, err)
	}
	defer dev.Close()
	write := func(at int, b []byte) error {
		if err := dev.Control(VendorOut, loadRAM, uint16(at), 0, b, controlTimeout); err != nil {
			return fmt.Errorf("The %s did not take its firmware: %w.", l.Name, err)
		}
		return nil
	}
	if err := write(cpuControl, []byte{1}); err != nil {
		return err
	}
	at := 0
	for part := range slices.Chunk(firmware, 1024) {
		if err := write(at, part); err != nil {
			return err
		}
		at += len(part)
	}
	// It may be off the bus before it has answered this one.
	_ = write(cpuControl, []byte{0})
	slog.Info("firmware loaded", "device", l.Name, "file", l.Firmware)
	return nil
}

// Use runs do with the device, one at a time, and connects anew after an
// error.
func (l *Link) Use(ctx context.Context, do func(*usbfs.Device) error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.dev == nil {
		return errors.New("the " + l.Name + " is not connected")
	}
	err := do(l.dev)
	if err != nil && ctx.Err() == nil {
		select {
		case l.broken <- struct{}{}:
		default:
		}
	}
	return err
}
