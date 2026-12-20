// Package rpc serves LogicService. It translates between protobuf and the
// core and decides nothing.
package rpc

import (
	"context"
	"encoding/binary"
	"time"

	pb "messwerk/gen/messwerk/v1"
	"messwerk/gen/messwerk/v1/messwerkv1connect"
	"messwerk/internal/kernel"
	"messwerk/internal/logic"
	"messwerk/internal/platform/rpcx"
)

// Handler implements messwerkv1connect.LogicServiceHandler.
type Handler struct {
	Service *logic.Service
	// Stop ends the open streams when the service stops.
	Stop <-chan struct{}
}

var _ messwerkv1connect.LogicServiceHandler = Handler{}

// mostWords keep an answer at a few megabytes.
const mostWords = 50_000

var edges = map[logic.Edge]pb.LogicEdge{
	logic.None:    pb.LogicEdge_LOGIC_EDGE_UNSPECIFIED,
	logic.Rising:  pb.LogicEdge_LOGIC_EDGE_RISING,
	logic.Falling: pb.LogicEdge_LOGIC_EDGE_FALLING,
	logic.Either:  pb.LogicEdge_LOGIC_EDGE_EITHER,
}

var doing = map[logic.State]pb.LogicDoing{
	logic.Idle:    pb.LogicDoing_LOGIC_DOING_NOTHING,
	logic.Waiting: pb.LogicDoing_LOGIC_DOING_WAITING,
	logic.Taking:  pb.LogicDoing_LOGIC_DOING_TAKING,
}

func toSettings(s logic.Settings) *pb.LogicSettings {
	return &pb.LogicSettings{
		Channels: uint32(s.Channels), Rate: uint32(s.Rate), LengthUs: s.Length.Microseconds(), Before: s.Before,
		Trigger: &pb.LogicTrigger{Edge: edges[s.Trigger.Edge], Channel: uint32(s.Trigger.Channel)},
	}
}

func fromSettings(p *pb.LogicSettings) (logic.Settings, error) {
	if p.GetChannels() >= 1<<logic.Channels {
		return logic.Settings{}, kernel.Fail(kernel.Invalid, "the channels go from 0 to %d", logic.Channels-1)
	}
	if us := p.GetLengthUs(); us < 0 || us > (24*time.Hour).Microseconds() {
		return logic.Settings{}, kernel.Fail(kernel.Invalid, "a capture lasts up to a day")
	}
	s := logic.Settings{
		Channels: uint16(p.GetChannels()), Rate: int(p.GetRate()), Length: time.Duration(p.GetLengthUs()) * time.Microsecond, Before: p.GetBefore(),
		Trigger: logic.Trigger{Edge: "unknown", Channel: int(p.GetTrigger().GetChannel())},
	}
	for e, x := range edges {
		if x == p.GetTrigger().GetEdge() {
			s.Trigger.Edge = e
		}
	}
	return s, nil
}

func toCapture(c *logic.Capture) *pb.LogicCapture {
	p := &pb.LogicCapture{
		Number: uint32(c.Number), At: rpcx.Time(c.At), Settings: toSettings(c.Settings), Samples: uint32(c.Samples), Cut: c.Cut,
	}
	if c.Trigger != nil {
		p.Trigger = new(uint32(*c.Trigger))
	}
	for _, a := range c.Activity() {
		p.Activity = append(p.Activity, &pb.LogicActivity{
			Channel: uint32(a.Channel), High: a.First, Edges: uint32(a.Edges), Shortest: uint32(a.Shortest), Period: uint32(a.Period),
		})
	}
	return p
}

// WatchLogic implements messwerkv1connect.LogicServiceHandler.
func (h Handler) WatchLogic(ctx context.Context, _ *pb.WatchLogicRequest, stream messwerkv1connect.LogicServiceWatchLogicServerStream) error {
	changes, end := h.Service.Watch()
	defer end()
	first := true
	var shown *logic.Capture
	return rpcx.Watch(ctx, h.Stop, changes, func() error {
		v := h.Service.View()
		m := &pb.WatchLogicResponse{
			State: pb.DeviceState_DEVICE_STATE_AWAY, Problem: v.Status.Problem, Settings: toSettings(v.Settings),
			Doing: doing[v.State], Taken: v.Taken, Failure: v.Problem,
		}
		if v.Status.Ready {
			m.State = pb.DeviceState_DEVICE_STATE_READY
		}
		if v.Capture != nil && v.Capture != shown {
			shown = v.Capture
			m.Capture = toCapture(v.Capture)
		}
		if first {
			first = false
			m.MostSamples = logic.MaxSamples
			for _, r := range logic.Rates {
				m.Rates = append(m.Rates, uint32(r))
			}
		}
		return stream.Send(m)
	})
}

func (h Handler) CaptureLogic(_ context.Context, r *pb.CaptureLogicRequest) (*pb.CaptureLogicResponse, error) {
	s, err := fromSettings(r.Settings)
	if err != nil {
		return nil, err
	}
	if err := h.Service.Start(s); err != nil {
		return nil, err
	}
	return &pb.CaptureLogicResponse{}, nil
}

func (h Handler) StopLogic(context.Context, *pb.StopLogicRequest) (*pb.StopLogicResponse, error) {
	h.Service.Stop()
	return &pb.StopLogicResponse{}, nil
}

func (h Handler) GetLogicWaves(_ context.Context, r *pb.GetLogicWavesRequest) (*pb.GetLogicWavesResponse, error) {
	c, err := h.Service.Capture(int(r.Capture))
	if err != nil {
		return nil, err
	}
	list, err := c.Columns(int(r.From), int(r.To), int(r.Columns))
	if err != nil {
		return nil, err
	}
	p := &pb.GetLogicWavesResponse{}
	for _, x := range list {
		p.Low = binary.LittleEndian.AppendUint16(p.Low, x.Low)
		p.High = binary.LittleEndian.AppendUint16(p.High, x.High)
	}
	return p, nil
}

func decoder(r *pb.GetLogicDecodingRequest) (logic.Decoder, error) {
	glitch := time.Duration(r.GlitchNs)
	channel := func(p *uint32) *int {
		if p == nil {
			return nil
		}
		return new(int(*p))
	}
	switch p := r.Protocol.(type) {
	case *pb.GetLogicDecodingRequest_Uart:
		u := logic.UART{Channel: int(p.Uart.Channel), Baud: p.Uart.Baud, Bits: int(p.Uart.Bits), Parity: logic.NoParity, Invert: p.Uart.Invert, Glitch: glitch}
		switch p.Uart.Parity {
		case pb.LogicParity_LOGIC_PARITY_EVEN:
			u.Parity = logic.Even
		case pb.LogicParity_LOGIC_PARITY_ODD:
			u.Parity = logic.Odd
		}
		return u, nil
	case *pb.GetLogicDecodingRequest_I2C:
		return logic.I2C{Clock: int(p.I2C.Clock), Data: int(p.I2C.Data), Glitch: glitch}, nil
	case *pb.GetLogicDecodingRequest_Spi:
		return logic.SPI{
			Clock: int(p.Spi.Clock), Out: channel(p.Spi.Out), In: channel(p.Spi.In), Select: channel(p.Spi.Select), SelectHigh: p.Spi.SelectHigh,
			Mode: int(p.Spi.Mode), Bits: int(p.Spi.Bits), LSBFirst: p.Spi.LsbFirst, Glitch: glitch,
		}, nil
	}
	return nil, kernel.Fail(kernel.Invalid, "choose a protocol")
}

func (h Handler) GetLogicDecoding(_ context.Context, r *pb.GetLogicDecodingRequest) (*pb.GetLogicDecodingResponse, error) {
	c, err := h.Service.Capture(int(r.Capture))
	if err != nil {
		return nil, err
	}
	d, err := decoder(r)
	if err != nil {
		return nil, err
	}
	list, found, err := d.Decode(c)
	if err != nil {
		return nil, err
	}
	p := &pb.GetLogicDecodingResponse{Baud: found.Baud}
	words := 0
	for _, m := range list {
		if words += len(m.Words[0]) + len(m.Words[1]); words > mostWords && len(p.Messages) > 0 {
			p.More = true
			break
		}
		p.Messages = append(p.Messages, &pb.LogicMessage{
			Start: uint32(m.Start), End: uint32(m.End), Words: toWords(m.Words[0]), WordsIn: toWords(m.Words[1]), Repeated: m.Repeated, Open: m.Open,
		})
	}
	return p, nil
}

func toWords(list []logic.Word) []*pb.LogicWord {
	var p []*pb.LogicWord
	for _, w := range list {
		p = append(p, &pb.LogicWord{Start: uint32(w.Start), End: uint32(w.End), Value: w.Value, Refused: w.Refused, Problem: w.Problem})
	}
	return p
}
