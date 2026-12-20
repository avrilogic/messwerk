package rpcx

import (
	"context"
	"time"
)

const (
	// watchFor is the life of a stream; the client opens the next one.
	watchFor = 10 * time.Minute
	// watchBeat lets a client notice a dead connection.
	watchBeat = 5 * time.Second
)

// Watch serves a stream that shows a state: it calls send at once, after
// every change and now and then without one, until the caller is gone, its
// time is over or stop is closed. While send is busy, changes fall together.
func Watch(ctx context.Context, stop <-chan struct{}, changes <-chan struct{}, send func() error) error {
	end := time.NewTimer(watchFor)
	defer end.Stop()
	beat := time.NewTicker(watchBeat)
	defer beat.Stop()
	for {
		if err := send(); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-stop:
			return nil
		case <-end.C:
			return nil
		case <-changes:
		case <-beat.C:
		}
	}
}
