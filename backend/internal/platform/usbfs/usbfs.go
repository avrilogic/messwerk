// Package usbfs talks to USB devices through Linux' own interface, the files
// below /dev/bus/usb. It does what the instruments here need and no more:
// find a device, control and bulk transfers, and reads queued ahead.
package usbfs

import "errors"

// ErrGone means the device was unplugged.
var ErrGone = errors.New("the device is gone")

// ErrTimeout means the device did not answer in time.
var ErrTimeout = errors.New("the device did not answer")

// ErrUnsupported is the answer on systems other than Linux.
var ErrUnsupported = errors.New("USB devices need Linux; MESSWERK_DEMO=true simulates them")

// Info describes a device that is plugged in.
type Info struct {
	Vendor, Product uint16
	// Revision is bcdDevice, the version the maker gave the device.
	Revision uint16
	// Path is its file below /dev/bus/usb.
	Path string
}
