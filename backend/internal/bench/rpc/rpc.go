// Package rpc serves BenchService.
package rpc

import (
	"context"
	"time"

	pb "messwerk/gen/messwerk/v1"
	"messwerk/gen/messwerk/v1/messwerkv1connect"
	"messwerk/internal/bench"
	"messwerk/internal/platform/rpcx"
)

// Handler implements messwerkv1connect.BenchServiceHandler.
type Handler struct {
	Look func() bench.Glance
	// Stop ends the open streams when the service stops.
	Stop <-chan struct{}
}

var _ messwerkv1connect.BenchServiceHandler = Handler{}

// every is how often it looks for something new.
const every = 500 * time.Millisecond

// WatchBench implements messwerkv1connect.BenchServiceHandler.
func (h Handler) WatchBench(ctx context.Context, _ *pb.WatchBenchRequest, stream messwerkv1connect.BenchServiceWatchBenchServerStream) error {
	ctx, end := context.WithCancel(ctx)
	defer end()
	changes := make(chan struct{}, 1)
	go h.compare(ctx, changes)
	return rpcx.Watch(ctx, h.Stop, changes, func() error { return stream.Send(toGlance(h.Look())) })
}

func (h Handler) compare(ctx context.Context, changes chan<- struct{}) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for last := h.Look(); ; {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if now := h.Look(); now != last {
			last = now
			select {
			case changes <- struct{}{}:
			default: // it is still busy with the last one and looks again
			}
		}
	}
}

func state(ready bool) pb.DeviceState {
	if ready {
		return pb.DeviceState_DEVICE_STATE_READY
	}
	return pb.DeviceState_DEVICE_STATE_AWAY
}

func toGlance(g bench.Glance) *pb.WatchBenchResponse {
	doing := pb.LogicDoing_LOGIC_DOING_NOTHING
	switch {
	case g.Logic.Waiting:
		doing = pb.LogicDoing_LOGIC_DOING_WAITING
	case g.Logic.Taking:
		doing = pb.LogicDoing_LOGIC_DOING_TAKING
	}
	return &pb.WatchBenchResponse{
		Scope: &pb.BenchScope{State: state(g.Scope.Ready), Running: g.Scope.Running},
		Logic: &pb.BenchLogic{State: state(g.Logic.Ready), Doing: doing, Captured: g.Logic.Captured},
		Meter: &pb.BenchMeter{
			State: state(g.Meter.Ready), Text: g.Meter.Text, Unit: g.Meter.Unit, RecordingSince: rpcx.Time(g.Meter.Since),
		},
		Video: &pb.BenchVideo{Devices: uint32(g.Video.Devices), RecordingSince: rpcx.Time(g.Video.Since)},
		Free:  g.Free,
	}
}
