// Package rpc serves VideoService. It translates between protobuf and the
// core and decides nothing.
package rpc

import (
	"context"
	"math"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/durationpb"

	pb "messwerk/gen/messwerk/v1"
	"messwerk/gen/messwerk/v1/messwerkv1connect"
	"messwerk/internal/kernel"
	"messwerk/internal/platform/rpcx"
	"messwerk/internal/video"
)

// Handler implements messwerkv1connect.VideoServiceHandler.
type Handler struct {
	Service *video.Service
	// Stop ends the open streams when the service stops.
	Stop <-chan struct{}
}

var _ messwerkv1connect.VideoServiceHandler = Handler{}

var changes = map[video.Changes]pb.VideoChanges{
	video.SmallChanges:  pb.VideoChanges_VIDEO_CHANGES_SMALL,
	video.NormalChanges: pb.VideoChanges_VIDEO_CHANGES_NORMAL,
	video.LargeChanges:  pb.VideoChanges_VIDEO_CHANGES_LARGE,
}

var states = map[video.State]pb.VideoRecordingState{
	video.Running:     pb.VideoRecordingState_VIDEO_RECORDING_STATE_RUNNING,
	video.Finished:    pb.VideoRecordingState_VIDEO_RECORDING_STATE_FINISHED,
	video.Interrupted: pb.VideoRecordingState_VIDEO_RECORDING_STATE_INTERRUPTED,
}

var ends = map[video.Reason]pb.VideoEnd{
	video.ByHand:   pb.VideoEnd_VIDEO_END_BY_HAND,
	video.StillFor: pb.VideoEnd_VIDEO_END_STILL,
	video.TooLong:  pb.VideoEnd_VIDEO_END_LONGEST,
	video.DiskFull: pb.VideoEnd_VIDEO_END_DISK_FULL,
	video.Gone:     pb.VideoEnd_VIDEO_END_GONE,
	video.Failure:  pb.VideoEnd_VIDEO_END_FAILED,
}

var kinds = map[video.ControlKind]pb.VideoControlKind{
	video.Slider: pb.VideoControlKind_VIDEO_CONTROL_KIND_SLIDER,
	video.Switch: pb.VideoControlKind_VIDEO_CONTROL_KIND_SWITCH,
	video.Menu:   pb.VideoControlKind_VIDEO_CONTROL_KIND_MENU,
	video.Button: pb.VideoControlKind_VIDEO_CONTROL_KIND_BUTTON,
}

func toSetup(s video.Setup) *pb.VideoSetup {
	return &pb.VideoSetup{
		Input: int32(s.Input), Standard: s.Standard, Format: s.Format, Width: int32(s.Width), Height: int32(s.Height),
		Rate: s.Rate, Shape: s.Shape, Interlaced: s.Interlaced, Card: s.Card,
	}
}

func fromSetup(s *pb.VideoSetup) video.Setup {
	rate := s.GetRate()
	if math.IsNaN(rate) {
		rate = -1 // the core refuses it
	}
	return video.Setup{
		Mode: video.Mode{
			Input: int(s.GetInput()), Standard: s.GetStandard(), Format: s.GetFormat(),
			Width: int(s.GetWidth()), Height: int(s.GetHeight()), Rate: rate,
		},
		Shape: s.GetShape(), Interlaced: s.GetInterlaced(), Card: s.GetCard(),
	}
}

func toOptions(o video.Options) *pb.VideoOptions {
	out := &pb.VideoOptions{Standards: o.Standards}
	for _, i := range o.Inputs {
		out.Inputs = append(out.Inputs, &pb.VideoInput{Index: int32(i.Index), Name: i.Name})
	}
	for _, f := range o.Formats {
		p := &pb.VideoFormat{Code: f.Code, Name: f.Name}
		for _, s := range f.Sizes {
			p.Sizes = append(p.Sizes, &pb.VideoSize{Width: int32(s.Width), Height: int32(s.Height), Rates: s.Rates})
		}
		out.Formats = append(out.Formats, p)
	}
	for _, c := range o.Controls {
		p := &pb.VideoControl{
			Id: c.ID, Name: c.Name, Kind: kinds[c.Kind], Min: int32(c.Min), Max: int32(c.Max), Step: int32(c.Step),
			Default: int32(c.Default), Value: int32(c.Value), Inactive: c.Inactive,
		}
		for _, x := range c.Choices {
			p.Choices = append(p.Choices, &pb.VideoControl_Choice{Value: int32(x.Value), Name: x.Name})
		}
		out.Controls = append(out.Controls, p)
	}
	return out
}

func toDuration(d time.Duration) *durationpb.Duration {
	if d == 0 {
		return nil
	}
	return durationpb.New(d)
}

func toVideo(s video.Summary) *pb.Video {
	return &pb.Video{
		Id: s.ID.String(), Version: s.Version, Name: s.Name, Source: s.Source, State: states[s.State], End: ends[s.Reason],
		StartedAt: rpcx.Time(s.StartedAt), EndedAt: rpcx.Time(s.EndedAt), Setup: toSetup(s.Setup), Size: s.Size,
	}
}

// WatchVideo implements messwerkv1connect.VideoServiceHandler.
func (h Handler) WatchVideo(ctx context.Context, r *pb.WatchVideoRequest, stream messwerkv1connect.VideoServiceWatchVideoServerStream) error {
	changed, end := h.Service.Watch()
	defer end()
	hide := func() {}
	defer func() { hide() }()
	shown := false
	sent := int64(-1)
	return rpcx.Watch(ctx, h.Stop, changed, func() error {
		if !shown && r.Device != "" {
			// A device that is plugged in later is shown then.
			if f, err := h.Service.Show(r.Device); err == nil {
				hide, shown = f, true
			}
		}
		v := h.Service.View(r.Device)
		m := &pb.WatchVideoResponse{Free: v.Free}
		for _, d := range v.Devices {
			m.Devices = append(m.Devices, &pb.VideoDevice{Id: d.ID, Name: d.Name, Detail: d.Detail, Recording: !d.Since.IsZero()})
		}
		for _, c := range v.Cards {
			m.Cards = append(m.Cards, &pb.SoundCard{Id: c.ID, Name: c.Name})
		}
		if c := v.Camera; c != nil {
			m.State = &pb.VideoState{
				Device: c.ID, PluggedIn: c.Here, Live: c.Live, Problem: c.Problem, SoundProblem: c.SoundProblem,
				Setup: toSetup(c.Setup), Rate: c.Rate, Still: durationpb.New(c.Still), Movement: c.Movement, Level: c.Level,
				Rule: &pb.VideoRule{Still: toDuration(c.Rule.Still), Changes: changes[c.Rule.Changes], Longest: toDuration(c.Rule.Longest)},
			}
			if c.Version != sent {
				m.State.Options, sent = toOptions(c.Options), c.Version
			}
			if x := c.Running; x != nil {
				m.State.Recording, m.State.Lost, m.State.Saving = toVideo(x.Summary), int32(x.Lost), x.Saving
			}
		}
		return stream.Send(m)
	})
}

func (h Handler) ConfigureVideo(_ context.Context, r *pb.ConfigureVideoRequest) (*pb.ConfigureVideoResponse, error) {
	if err := h.Service.Configure(r.Device, fromSetup(r.Setup)); err != nil {
		return nil, err
	}
	return &pb.ConfigureVideoResponse{}, nil
}

func (h Handler) SetVideoControl(_ context.Context, r *pb.SetVideoControlRequest) (*pb.SetVideoControlResponse, error) {
	if err := h.Service.SetControl(r.Device, r.Control, int64(r.Value)); err != nil {
		return nil, err
	}
	return &pb.SetVideoControlResponse{}, nil
}

func (h Handler) ResetVideoControls(_ context.Context, r *pb.ResetVideoControlsRequest) (*pb.ResetVideoControlsResponse, error) {
	if err := h.Service.ResetControls(r.Device); err != nil {
		return nil, err
	}
	return &pb.ResetVideoControlsResponse{}, nil
}

func (h Handler) SetVideoRule(_ context.Context, r *pb.SetVideoRuleRequest) (*pb.SetVideoRuleResponse, error) {
	rule := video.Rule{Still: r.Rule.GetStill().AsDuration(), Longest: r.Rule.GetLongest().AsDuration()}
	for c, p := range changes {
		if p == r.Rule.GetChanges() {
			rule.Changes = c
		}
	}
	if err := h.Service.SetRule(r.Device, rule); err != nil {
		return nil, err
	}
	return &pb.SetVideoRuleResponse{}, nil
}

func (h Handler) StartVideo(_ context.Context, r *pb.StartVideoRequest) (*pb.StartVideoResponse, error) {
	rec, err := h.Service.Start(r.Device, r.Name)
	if err != nil {
		return nil, err
	}
	return &pb.StartVideoResponse{Video: toVideo(video.Summary{Data: rec.Data()})}, nil
}

func (h Handler) StopVideo(_ context.Context, r *pb.StopVideoRequest) (*pb.StopVideoResponse, error) {
	id, err := rpcx.ID(r.Id)
	if err != nil {
		return nil, err
	}
	if _, err := h.Service.Stop(id); err != nil {
		return nil, err
	}
	s, err := h.Service.Get(id)
	if err != nil {
		return nil, err
	}
	return &pb.StopVideoResponse{Video: toVideo(s)}, nil
}

func (h Handler) RenameVideo(_ context.Context, r *pb.RenameVideoRequest) (*pb.RenameVideoResponse, error) {
	id, err := rpcx.ID(r.Id)
	if err != nil {
		return nil, err
	}
	if _, err := h.Service.Rename(id, r.Version, r.Name); err != nil {
		return nil, err
	}
	s, err := h.Service.Get(id)
	if err != nil {
		return nil, err
	}
	return &pb.RenameVideoResponse{Video: toVideo(s)}, nil
}

func (h Handler) DeleteVideo(_ context.Context, r *pb.DeleteVideoRequest) (*pb.DeleteVideoResponse, error) {
	id, err := rpcx.ID(r.Id)
	if err != nil {
		return nil, err
	}
	if err := h.Service.Delete(id, r.Version); err != nil {
		return nil, err
	}
	return &pb.DeleteVideoResponse{}, nil
}

func (h Handler) ListVideos(_ context.Context, r *pb.ListVideosRequest) (*pb.ListVideosResponse, error) {
	before := uuid.Nil()
	if r.PageToken != "" {
		var err error
		if before, err = uuid.Parse(r.PageToken); err != nil {
			return nil, kernel.Fail(kernel.Invalid, "the page token is not valid; start with the first page")
		}
	}
	list, next, err := h.Service.List(before, int(r.PageSize))
	if err != nil {
		return nil, err
	}
	res := &pb.ListVideosResponse{}
	if next != uuid.Nil() {
		res.NextPageToken = next.String()
	}
	for _, s := range list {
		res.Videos = append(res.Videos, toVideo(s))
	}
	return res, nil
}

func (h Handler) GetVideo(_ context.Context, r *pb.GetVideoRequest) (*pb.GetVideoResponse, error) {
	id, err := rpcx.ID(r.Id)
	if err != nil {
		return nil, err
	}
	s, err := h.Service.Get(id)
	if err != nil {
		return nil, err
	}
	return &pb.GetVideoResponse{Video: toVideo(s)}, nil
}
