// Package rpc serves MeterService. It translates between protobuf and the
// core and decides nothing.
package rpc

import (
	"context"
	"math"
	"time"
	"uuid"

	pb "messwerk/gen/messwerk/v1"
	"messwerk/gen/messwerk/v1/messwerkv1connect"
	"messwerk/internal/kernel"
	"messwerk/internal/meter"
	"messwerk/internal/platform/rpcx"
)

// Handler implements messwerkv1connect.MeterServiceHandler.
type Handler struct {
	Service *meter.Service
	// Stop ends the open streams when the service stops.
	Stop <-chan struct{}
}

var _ messwerkv1connect.MeterServiceHandler = Handler{}

var functions = map[meter.Function]pb.MeterFunction{
	meter.VoltDC:      pb.MeterFunction_METER_FUNCTION_VOLT_DC,
	meter.VoltAC:      pb.MeterFunction_METER_FUNCTION_VOLT_AC,
	meter.MilliampDC:  pb.MeterFunction_METER_FUNCTION_MILLIAMP_DC,
	meter.MilliampAC:  pb.MeterFunction_METER_FUNCTION_MILLIAMP_AC,
	meter.AmpDC:       pb.MeterFunction_METER_FUNCTION_AMP_DC,
	meter.AmpAC:       pb.MeterFunction_METER_FUNCTION_AMP_AC,
	meter.Ohm:         pb.MeterFunction_METER_FUNCTION_OHM,
	meter.Continuity:  pb.MeterFunction_METER_FUNCTION_CONTINUITY,
	meter.Diode:       pb.MeterFunction_METER_FUNCTION_DIODE,
	meter.Capacitance: pb.MeterFunction_METER_FUNCTION_CAPACITANCE,
	meter.Temperature: pb.MeterFunction_METER_FUNCTION_TEMPERATURE,
}

func fromFunction(p pb.MeterFunction) (meter.Function, error) {
	for f, v := range functions {
		if v == p {
			return f, nil
		}
	}
	return "", kernel.Fail(kernel.Invalid, "unknown kind of measurement %d", p)
}

var states = map[meter.State]pb.RecordingState{
	meter.Running:     pb.RecordingState_RECORDING_STATE_RUNNING,
	meter.Finished:    pb.RecordingState_RECORDING_STATE_FINISHED,
	meter.Interrupted: pb.RecordingState_RECORDING_STATE_INTERRUPTED,
}

func toRecording(d meter.Data, points int64) *pb.Recording {
	return &pb.Recording{
		Id: d.ID.String(), Version: d.Version, Name: d.Name, Function: functions[d.Function], State: states[d.State],
		StartedAt: rpcx.Time(d.StartedAt), EndedAt: rpcx.Time(d.EndedAt), Points: points, IntervalSeconds: seconds(d.Interval),
	}
}

func seconds(d time.Duration) int32 { return int32(d / time.Second) }

func toPoints(list []meter.Point) *pb.MeterPoints {
	p := &pb.MeterPoints{AtMs: make([]int64, len(list)), Value: make([]float64, len(list))}
	for i, v := range list {
		p.AtMs[i], p.Value[i] = v.At.UnixMilli(), v.Value
		if v.Overload {
			p.Value[i] = math.NaN()
		}
	}
	return p
}

// WatchMeter implements messwerkv1connect.MeterServiceHandler.
func (h Handler) WatchMeter(ctx context.Context, _ *pb.WatchMeterRequest, stream messwerkv1connect.MeterServiceWatchMeterServerStream) error {
	changes, end := h.Service.Watch()
	defer end()
	first := true
	var sent time.Time // the newest point that went out
	return rpcx.Watch(ctx, h.Stop, changes, func() error {
		v := h.Service.View()
		m := &pb.WatchMeterResponse{State: pb.DeviceState_DEVICE_STATE_AWAY, Problem: v.Status.Problem, IntervalSeconds: seconds(v.Interval)}
		if v.Status.Ready {
			m.State = pb.DeviceState_DEVICE_STATE_READY
		}
		if r := v.Reading; r != nil {
			m.Reading = &pb.MeterReading{
				At: rpcx.Time(r.At), Function: functions[r.Function], Text: r.Text, Unit: r.Unit, Value: r.Value,
				Overload: r.Overload, Range: r.Range, AutoRange: r.AutoRange, Relative: r.Relative,
			}
		}
		if v.Running != nil {
			m.Recording = toRecording(v.Running.Data, v.Running.Points)
		}
		if first {
			first = false
			for _, d := range meter.Intervals {
				m.Intervals = append(m.Intervals, seconds(d))
			}
			for _, mode := range meter.Modes {
				m.Modes = append(m.Modes, &pb.MeterMode{Function: functions[mode.Function], Ranges: mode.Ranges})
			}
		}
		if points := h.Service.History(sent); len(points) > 0 {
			m.History, sent = toPoints(points), points[len(points)-1].At
		}
		return stream.Send(m)
	})
}

func (h Handler) SelectMeterMode(ctx context.Context, r *pb.SelectMeterModeRequest) (*pb.SelectMeterModeResponse, error) {
	f, err := fromFunction(r.Function)
	if err != nil {
		return nil, err
	}
	if err := h.Service.Select(ctx, f, r.Range); err != nil {
		return nil, err
	}
	return &pb.SelectMeterModeResponse{}, nil
}

func (h Handler) SetMeterRelative(ctx context.Context, r *pb.SetMeterRelativeRequest) (*pb.SetMeterRelativeResponse, error) {
	if err := h.Service.Relative(ctx, r.Relative); err != nil {
		return nil, err
	}
	return &pb.SetMeterRelativeResponse{}, nil
}

func (h Handler) SetMeterInterval(_ context.Context, r *pb.SetMeterIntervalRequest) (*pb.SetMeterIntervalResponse, error) {
	if err := h.Service.SetInterval(time.Duration(r.Seconds) * time.Second); err != nil {
		return nil, err
	}
	return &pb.SetMeterIntervalResponse{}, nil
}

func (h Handler) StartRecording(_ context.Context, r *pb.StartRecordingRequest) (*pb.StartRecordingResponse, error) {
	rec, err := h.Service.Start(r.Name)
	if err != nil {
		return nil, err
	}
	return &pb.StartRecordingResponse{Recording: toRecording(rec.Data(), 0)}, nil
}

func (h Handler) StopRecording(_ context.Context, r *pb.StopRecordingRequest) (*pb.StopRecordingResponse, error) {
	id, err := rpcx.ID(r.Id)
	if err != nil {
		return nil, err
	}
	rec, err := h.Service.Stop(id)
	if err != nil {
		return nil, err
	}
	return &pb.StopRecordingResponse{Recording: toRecording(rec.Data(), 0)}, nil
}

func (h Handler) RenameRecording(_ context.Context, r *pb.RenameRecordingRequest) (*pb.RenameRecordingResponse, error) {
	id, err := rpcx.ID(r.Id)
	if err != nil {
		return nil, err
	}
	rec, err := h.Service.Rename(id, r.Version, r.Name)
	if err != nil {
		return nil, err
	}
	return &pb.RenameRecordingResponse{Recording: toRecording(rec.Data(), 0)}, nil
}

func (h Handler) DeleteRecording(_ context.Context, r *pb.DeleteRecordingRequest) (*pb.DeleteRecordingResponse, error) {
	id, err := rpcx.ID(r.Id)
	if err != nil {
		return nil, err
	}
	if err := h.Service.Delete(id, r.Version); err != nil {
		return nil, err
	}
	return &pb.DeleteRecordingResponse{}, nil
}

func (h Handler) ListRecordings(_ context.Context, r *pb.ListRecordingsRequest) (*pb.ListRecordingsResponse, error) {
	before := uuid.Nil()
	if r.PageToken != "" {
		var err error
		if before, err = uuid.Parse(r.PageToken); err != nil {
			return nil, kernel.Fail(kernel.Invalid, "the page token is not valid; start with the first page")
		}
	}
	rows, next, err := h.Service.List(before, int(r.PageSize))
	if err != nil {
		return nil, err
	}
	res := &pb.ListRecordingsResponse{}
	if next != uuid.Nil() {
		res.NextPageToken = next.String()
	}
	for _, s := range rows {
		res.Recordings = append(res.Recordings, toRecording(s.Data, s.Points))
	}
	return res, nil
}

func (h Handler) GetRecording(_ context.Context, r *pb.GetRecordingRequest) (*pb.GetRecordingResponse, error) {
	id, err := rpcx.ID(r.Id)
	if err != nil {
		return nil, err
	}
	rec, points, err := h.Service.Get(id)
	if err != nil {
		return nil, err
	}
	return &pb.GetRecordingResponse{Recording: toRecording(rec.Data(), int64(len(points))), Points: toPoints(points)}, nil
}
