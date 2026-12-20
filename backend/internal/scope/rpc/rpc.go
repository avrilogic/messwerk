// Package rpc serves ScopeService. It translates between protobuf and the
// core and decides nothing.
package rpc

import (
	"context"
	"time"

	pb "messwerk/gen/messwerk/v1"
	"messwerk/gen/messwerk/v1/messwerkv1connect"
	"messwerk/internal/kernel"
	"messwerk/internal/platform/rpcx"
	"messwerk/internal/scope"
)

// Handler implements messwerkv1connect.ScopeServiceHandler.
type Handler struct {
	Service *scope.Service
	// Stop ends the open streams when the service stops.
	Stop <-chan struct{}
}

var _ messwerkv1connect.ScopeServiceHandler = Handler{}

func toSettings(s scope.Settings) *pb.ScopeSettings {
	p := &pb.ScopeSettings{
		TimePerDivNs: s.TimePerDiv.Nanoseconds(),
		Trigger: &pb.ScopeTrigger{
			Source: uint32(s.Trigger.Source + 1), Slope: pb.ScopeSlope_SCOPE_SLOPE_RISING,
			Mode: pb.ScopeTriggerMode_SCOPE_TRIGGER_MODE_AUTO, Level: s.Trigger.Level, Position: s.Trigger.Position,
		},
	}
	if s.Trigger.Slope == scope.Falling {
		p.Trigger.Slope = pb.ScopeSlope_SCOPE_SLOPE_FALLING
	}
	if s.Trigger.Mode == scope.Normal {
		p.Trigger.Mode = pb.ScopeTriggerMode_SCOPE_TRIGGER_MODE_NORMAL
	}
	for _, c := range s.Channels {
		p.Channels = append(p.Channels, &pb.ScopeChannel{
			On: c.On, VoltsPerDiv: c.VoltsPerDiv, Probe: uint32(c.Probe), Position: c.Position, Ac: c.AC, Invert: c.Invert,
		})
	}
	return p
}

// fromSettings leaves every rule to the core; what is missing becomes
// something the core refuses.
func fromSettings(p *pb.ScopeSettings) (scope.Settings, error) {
	var s scope.Settings
	if len(p.GetChannels()) != len(s.Channels) {
		return s, kernel.Fail(kernel.Invalid, "the settings need %d channels", len(s.Channels))
	}
	for i, c := range p.Channels {
		s.Channels[i] = scope.Channel{
			On: c.On, VoltsPerDiv: c.VoltsPerDiv, Probe: int(c.Probe), Position: c.Position, AC: c.Ac, Invert: c.Invert,
		}
	}
	t := p.GetTrigger()
	s.TimePerDiv = time.Duration(p.TimePerDivNs)
	s.Trigger = scope.Trigger{Source: int(t.GetSource()) - 1, Level: t.GetLevel(), Position: t.GetPosition()}
	switch t.GetSlope() {
	case pb.ScopeSlope_SCOPE_SLOPE_RISING:
		s.Trigger.Slope = scope.Rising
	case pb.ScopeSlope_SCOPE_SLOPE_FALLING:
		s.Trigger.Slope = scope.Falling
	}
	switch t.GetMode() {
	case pb.ScopeTriggerMode_SCOPE_TRIGGER_MODE_AUTO:
		s.Trigger.Mode = scope.Auto
	case pb.ScopeTriggerMode_SCOPE_TRIGGER_MODE_NORMAL:
		s.Trigger.Mode = scope.Normal
	}
	return s, nil
}

func toFrame(f *scope.Frame) *pb.ScopeFrame {
	p := &pb.ScopeFrame{Start: f.Start, Step: f.Step, SampleRate: float64(f.SampleRate), Triggered: f.Triggered, Rolling: f.Rolling}
	for _, t := range f.Traces {
		m := t.Measurements
		p.Traces = append(p.Traces, &pb.ScopeTrace{
			Channel: uint32(t.Channel + 1), Low: t.Low, High: t.High, Scale: t.Scale, Offset: t.Offset,
			Measurements: &pb.ScopeMeasurements{
				Min: m.Min, Max: m.Max, Mean: m.Mean, Rms: m.RMS, Frequency: m.Frequency, Duty: m.Duty, Clipped: m.Clipped,
			},
		})
	}
	return p
}

// WatchScope implements messwerkv1connect.ScopeServiceHandler.
func (h Handler) WatchScope(ctx context.Context, _ *pb.WatchScopeRequest, stream messwerkv1connect.ScopeServiceWatchScopeServerStream) error {
	changes, end := h.Service.Watch()
	defer end()
	first := true
	var shown *scope.Frame
	return rpcx.Watch(ctx, h.Stop, changes, func() error {
		v := h.Service.View()
		m := &pb.WatchScopeResponse{
			State: pb.DeviceState_DEVICE_STATE_AWAY, Problem: v.Status.Problem, Settings: toSettings(v.Settings),
			Running: v.Running, Single: v.Single, Waiting: v.Waiting,
		}
		if v.Status.Ready {
			m.State = pb.DeviceState_DEVICE_STATE_READY
		}
		if v.Frame != nil && v.Frame != shown {
			shown = v.Frame
			m.Frame = toFrame(v.Frame)
		}
		if first {
			first = false
			m.VoltsPerDiv = scope.VoltsPerDiv
			for _, t := range scope.TimesPerDiv {
				m.TimePerDivNs = append(m.TimePerDivNs, t.Nanoseconds())
			}
		}
		return stream.Send(m)
	})
}

func (h Handler) SetScopeSettings(_ context.Context, r *pb.SetScopeSettingsRequest) (*pb.SetScopeSettingsResponse, error) {
	s, err := fromSettings(r.Settings)
	if err != nil {
		return nil, err
	}
	if err := h.Service.Set(s); err != nil {
		return nil, err
	}
	return &pb.SetScopeSettingsResponse{}, nil
}

func (h Handler) RunScope(_ context.Context, r *pb.RunScopeRequest) (*pb.RunScopeResponse, error) {
	switch r.Run {
	case pb.ScopeRun_SCOPE_RUN_RUN:
		h.Service.Start()
	case pb.ScopeRun_SCOPE_RUN_STOP:
		h.Service.Stop()
	case pb.ScopeRun_SCOPE_RUN_SINGLE:
		h.Service.Single()
	default:
		return nil, kernel.Fail(kernel.Invalid, "say whether to run, to stop or to take a single picture")
	}
	return &pb.RunScopeResponse{}, nil
}

func (h Handler) AutoSetScope(ctx context.Context, _ *pb.AutoSetScopeRequest) (*pb.AutoSetScopeResponse, error) {
	if err := h.Service.AutoSet(ctx); err != nil {
		return nil, err
	}
	return &pb.AutoSetScopeResponse{}, nil
}

func (h Handler) ZeroScope(ctx context.Context, r *pb.ZeroScopeRequest) (*pb.ZeroScopeResponse, error) {
	if err := h.Service.Zero(ctx, int(r.Channel)-1); err != nil {
		return nil, err
	}
	return &pb.ZeroScopeResponse{}, nil
}

func (h Handler) GetScopeCapture(context.Context, *pb.GetScopeCaptureRequest) (*pb.GetScopeCaptureResponse, error) {
	f, err := h.Service.Last()
	if err != nil {
		return nil, err
	}
	return &pb.GetScopeCaptureResponse{Frame: toFrame(&f)}, nil
}
