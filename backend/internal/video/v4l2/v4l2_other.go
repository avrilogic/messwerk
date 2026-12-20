//go:build !linux

package v4l2

import (
	"context"
	"errors"

	"messwerk/internal/video"
)

// Devices finds nothing: Video4Linux exists on Linux only.
type Devices struct{}

var _ video.Devices = Devices{}

// Run implements video.Devices.
func (Devices) Run(ctx context.Context, plugged func(video.Plugged)) {
	plugged(video.Plugged{})
	<-ctx.Done()
}

// Open implements video.Devices.
func (Devices) Open(string) (video.Device, error) {
	return nil, errors.New("video devices work on Linux only")
}
