//go:build !linux

package usbfs

import (
	"context"
	"time"
)

// List finds nothing here.
func List() ([]Info, error) { return nil, ErrUnsupported }

// Device is an open USB device.
type Device struct{}

func Open(string, uint32) (*Device, error) { return nil, ErrUnsupported }

func (*Device) Close() error { return nil }

func (*Device) Control(uint8, uint8, uint16, uint16, []byte, time.Duration) error {
	return ErrUnsupported
}

func (*Device) Bulk(uint8, []byte, time.Duration) (int, error) { return 0, ErrUnsupported }

func (*Device) ClearHalt(uint8) error { return ErrUnsupported }

func (*Device) Queue(uint8, ...int) (*Queue, error) { return nil, ErrUnsupported }

// Queue holds reads that wait in the kernel.
type Queue struct{}

func (*Queue) Next(context.Context, time.Duration) ([]byte, error) { return nil, ErrUnsupported }

func (*Queue) Again() error { return ErrUnsupported }

func (*Queue) Close() {}
