// Package mcp gives the oscilloscope to agents.
package mcp

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strconv"
	"sync"
	"time"

	"messwerk/internal/kernel"
	"messwerk/internal/platform/mcpx"
	"messwerk/internal/scope"
)

// lease is how long the instrument goes on sampling after a call, so that it
// does not miss a trigger between two of them.
const lease = 2 * time.Minute

type tools struct {
	*scope.Service

	mu  sync.Mutex
	end *time.Timer
}

// Register adds the tools of the oscilloscope.
func Register(s *mcpx.Server, o *scope.Service) {
	t := &tools{Service: o}
	mcpx.Read(s, "scope_read", "Read the oscilloscope: settings, measurements of each channel (volts at the probe's tip, frequency, duty cycle) and a picture "+
		"(channel 1 yellow, channel 2 cyan, 10 fields across, 8 up, the small marks show zero volts and the trigger). While it runs, this waits for a fresh capture. "+
		"Ask for edges to decode a digital signal such as UART: you get the time of every crossing from all samples of the capture. Ask for points for the curve as numbers.", t.read)
	mcpx.Operate(s, "scope_set", "Change the oscilloscope; what you leave out stays. To catch a single event: set the trigger and run=single, make the event happen, then call scope_read. "+
		"It has two channels of 20 MHz at most and a resolution of 8 bits. Its ground is the computer's ground.", t.set)
}

// keep makes the instrument sample for a while longer.
func (t *tools) keep() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.end != nil && t.end.Reset(lease) {
		return
	}
	_, end := t.Watch()
	t.end = time.AfterFunc(lease, end)
}

type channel struct {
	Channel     int     `json:"channel"`
	On          bool    `json:"on"`
	VoltsPerDiv float64 `json:"volts_per_div"`
	Probe       int     `json:"probe"`
	Position    float64 `json:"position"`
	AC          bool    `json:"ac"`
	Invert      bool    `json:"invert"`
}

type triggerOut struct {
	Channel  int     `json:"channel"`
	Slope    string  `json:"slope"`
	Mode     string  `json:"mode"`
	Level    float64 `json:"level"`
	Position float64 `json:"position"`
}

type settings struct {
	TimePerDiv float64    `json:"time_per_div_s"`
	Channels   []channel  `json:"channels"`
	Trigger    triggerOut `json:"trigger"`
}

func toSettings(s scope.Settings) settings {
	o := settings{TimePerDiv: s.TimePerDiv.Seconds(), Trigger: triggerOut{
		s.Trigger.Source + 1, string(s.Trigger.Slope), string(s.Trigger.Mode), s.Trigger.Level, s.Trigger.Position,
	}}
	for i, c := range s.Channels {
		o.Channels = append(o.Channels, channel{i + 1, c.On, c.VoltsPerDiv, c.Probe, c.Position, c.AC, c.Invert})
	}
	return o
}

type setIn struct {
	Auto       bool     `json:"auto,omitempty" jsonschema:"first look for a signal and set everything to show it"`
	TimePerDiv *float64 `json:"time_per_div_s,omitempty" jsonschema:"seconds per field: 1, 2 or 5 times a power of ten, from 1e-7 to 1; the screen has 10 fields"`
	Channels   []struct {
		Channel     int      `json:"channel" jsonschema:"1 or 2"`
		On          *bool    `json:"on,omitempty"`
		VoltsPerDiv *float64 `json:"volts_per_div,omitempty" jsonschema:"at the input, before the probe's factor: 0.02, 0.05, 0.1, 0.2, 0.5, 1 or 2; the screen has 8 fields"`
		Probe       *int     `json:"probe,omitempty" jsonschema:"factor of the probe: 1, 10 or 100; it must match the switch on the probe"`
		Position    *float64 `json:"position,omitempty" jsonschema:"where zero volts lies, in fields above the middle"`
		AC          *bool    `json:"ac,omitempty" jsonschema:"show the signal without its mean"`
		Invert      *bool    `json:"invert,omitempty"`
	} `json:"channels,omitempty"`
	Trigger *struct {
		Channel  *int     `json:"channel,omitempty" jsonschema:"1 or 2"`
		Slope    *string  `json:"slope,omitempty" jsonschema:"rising or falling"`
		Mode     *string  `json:"mode,omitempty" jsonschema:"auto shows the signal without a trigger too, normal waits for one"`
		Level    *float64 `json:"level,omitempty" jsonschema:"volts at the probe's tip"`
		Position *float64 `json:"position,omitempty" jsonschema:"where the trigger stands on the screen, 0 is left and 1 is right; 0.1 shows mostly what comes after it"`
	} `json:"trigger,omitempty"`
	Run string `json:"run,omitempty" jsonschema:"run: capture again and again; single: wait for one trigger and stop; stop: keep the last capture"`
}

// put takes over what was given.
func put[T any](to *T, from *T) {
	if from != nil {
		*to = *from
	}
}

func (t *tools) set(ctx context.Context, in setIn) (any, error) {
	if !slices.Contains([]string{"", "run", "single", "stop"}, in.Run) {
		return nil, kernel.Fail(kernel.Invalid, "run is run, single or stop")
	}
	t.keep()
	if in.Auto {
		if err := t.AutoSet(ctx); err != nil {
			return nil, err
		}
	}
	s := t.View().Settings
	if in.TimePerDiv != nil {
		s.TimePerDiv = time.Duration(math.Round(min(max(*in.TimePerDiv, 0), 1e3) * 1e9))
	}
	for _, c := range in.Channels {
		if c.Channel < 1 || c.Channel > len(s.Channels) {
			return nil, kernel.Fail(kernel.Invalid, "the channel must be 1 or 2")
		}
		to := &s.Channels[c.Channel-1]
		put(&to.On, c.On)
		put(&to.VoltsPerDiv, c.VoltsPerDiv)
		put(&to.Probe, c.Probe)
		put(&to.Position, c.Position)
		put(&to.AC, c.AC)
		put(&to.Invert, c.Invert)
	}
	if g := in.Trigger; g != nil {
		if g.Channel != nil {
			s.Trigger.Source = *g.Channel - 1
		}
		if g.Slope != nil {
			s.Trigger.Slope = scope.Slope(*g.Slope)
		}
		if g.Mode != nil {
			s.Trigger.Mode = scope.TriggerMode(*g.Mode)
		}
		put(&s.Trigger.Level, g.Level)
		put(&s.Trigger.Position, g.Position)
	}
	if err := t.Set(s); err != nil {
		return nil, err
	}
	switch in.Run {
	case "run":
		t.Start()
	case "single":
		t.Single()
	case "stop":
		t.Stop()
	}
	v := t.View()
	return map[string]any{"doing": doing(v), "settings": toSettings(v.Settings)}, nil
}

func doing(v scope.View) string {
	switch {
	case !v.Status.Ready:
		return cmp.Or(v.Status.Problem, "not connected")
	case v.Waiting:
		return "waiting for the trigger"
	case v.Running:
		return "running"
	}
	return "stopped"
}

type readIn struct {
	Wait    float64 `json:"wait_s,omitempty" jsonschema:"how long to wait for a capture, up to 50 seconds; 5 if left out"`
	Picture *bool   `json:"picture,omitempty" jsonschema:"false leaves the picture out"`
	Points  int     `json:"points,omitempty" jsonschema:"also return the curve with so many points, up to 2000; each has the lowest and the highest sample of its span"`
	Edges   *struct {
		Channel int      `json:"channel" jsonschema:"1 or 2"`
		Level   *float64 `json:"level,omitempty" jsonschema:"volts; the middle of the signal if left out"`
		Most    int      `json:"most,omitempty" jsonschema:"at most so many, up to 5000; 500 if left out"`
	} `json:"edges,omitempty" jsonschema:"also return when the signal of a channel crosses a level"`
}

type measurements struct {
	Channel   int     `json:"channel"`
	Min       number  `json:"min"`
	Max       number  `json:"max"`
	Mean      number  `json:"mean"`
	RMS       number  `json:"rms"`
	Frequency *number `json:"frequency,omitempty"`
	Duty      *number `json:"duty,omitempty"`
	Clipped   bool    `json:"clipped,omitempty"`
}

// number is written with as many digits as mean something.
type number float64

func (n number) MarshalJSON() ([]byte, error) { return digits(float64(n), 4), nil }

func digits(v float64, n int) []byte {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', n, 64), 64)
	return strconv.AppendFloat(nil, r, 'g', -1, 64)
}

// instant is a time; a capture has up to 25,000 samples.
type instant float64

func (n instant) MarshalJSON() ([]byte, error) { return digits(float64(n), 7), nil }

type curve struct {
	Channel int      `json:"channel"`
	Start   instant  `json:"start_s"`
	Step    instant  `json:"step_s"`
	Low     []number `json:"low"`
	High    []number `json:"high,omitempty"`
}

type edgesOut struct {
	Channel int    `json:"channel"`
	Level   number `json:"level"`
	// Rises says what the first edge does; after that they take turns.
	Rises bool      `json:"first_rises"`
	At    []instant `json:"at_s"`
	More  bool      `json:"more,omitempty"`
}

type readOut struct {
	Doing        string         `json:"doing"`
	Settings     settings       `json:"settings"`
	Triggered    bool           `json:"triggered"`
	SampleRate   int            `json:"samples_per_s"`
	Start        instant        `json:"start_s"`
	End          instant        `json:"end_s"`
	Measurements []measurements `json:"measurements"`
	Curves       []curve        `json:"curves,omitempty"`
	Edges        *edgesOut      `json:"edges,omitempty"`
}

func (t *tools) read(ctx context.Context, in readIn) (any, error) {
	if !(in.Wait >= 0 && in.Wait <= 50) || in.Points < 0 || in.Points > 2000 {
		return nil, kernel.Fail(kernel.Invalid, "wait_s goes up to 50 and points up to 2000")
	}
	v, err := t.fresh(ctx, time.Duration(cmp.Or(in.Wait, 5)*float64(time.Second)))
	if err != nil {
		return nil, err
	}
	f := v.Frame
	o := readOut{
		Doing: doing(v), Settings: toSettings(v.Settings), Triggered: f.Triggered, SampleRate: f.SampleRate,
		Start: instant(f.Start), Measurements: []measurements{},
	}
	for _, c := range f.Traces {
		m := c.Measurements
		e := measurements{
			Channel: c.Channel + 1, Min: number(m.Min), Max: number(m.Max), Mean: number(m.Mean), RMS: number(m.RMS), Clipped: m.Clipped,
		}
		if m.Frequency > 0 {
			e.Frequency, e.Duty = new(number(m.Frequency)), new(number(m.Duty))
		}
		o.Measurements = append(o.Measurements, e)
		o.End = instant(f.Start + float64(len(c.Low)-1)*f.Step)
	}
	if in.Points > 0 {
		all, err := t.Last()
		if err != nil {
			return nil, err
		}
		for _, c := range all.Traces {
			o.Curves = append(o.Curves, thin(all, c, in.Points))
		}
	}
	if e := in.Edges; e != nil {
		list, level, more, err := t.Edges(e.Channel-1, e.Level, min(max(cmp.Or(e.Most, 500), 1), 5000))
		if err != nil {
			return nil, err
		}
		o.Edges = &edgesOut{Channel: e.Channel, Level: number(level), At: []instant{}, More: more, Rises: len(list) > 0 && list[0].Rising}
		for _, x := range list {
			o.Edges.At = append(o.Edges.At, instant(x.At))
		}
	}
	if in.Picture != nil && !*in.Picture {
		return o, nil
	}
	png, err := draw(v.Settings, f)
	return mcpx.WithPicture{Data: o, Type: "image/png", Bytes: png}, err
}

// fresh waits for a capture that began after the call; of a stopped
// instrument it returns the last one.
func (t *tools) fresh(ctx context.Context, wait time.Duration) (scope.View, error) {
	t.keep()
	changed, end := t.Watch()
	defer end()
	late := time.After(wait)
	v := t.View()
	was, news, single := v.Frame, 0, v.Waiting
	for {
		v = t.View()
		if v.Frame != was {
			was = v.Frame
			news++
		}
		switch {
		case !v.Status.Ready:
			return v, kernel.Fail(kernel.Precondition, "%s", cmp.Or(v.Status.Problem, "the oscilloscope is not ready"))
		case v.Frame == nil || v.Waiting:
		case !v.Running || single || news > 1 || news == 1 && v.Frame.Rolling:
			// The first one in running mode may have begun before the call.
			return v, nil
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return v, ctx.Err()
		case <-late:
			switch {
			case v.Waiting:
				return v, kernel.Fail(kernel.Precondition, "no trigger within %v; it goes on waiting for two minutes, so you can call scope_read again", wait)
			case v.Running && v.Frame != nil && news > 0:
				return v, nil
			case v.Settings.Trigger.Mode == scope.Normal:
				return v, kernel.Fail(kernel.Precondition, "no trigger within %v; check its level and channel, or use the mode auto", wait)
			}
			return v, kernel.Fail(kernel.Precondition, "no capture within %v", wait)
		}
	}
}

// thin makes a curve of so many points out of every sample.
func thin(f scope.Frame, t scope.Trace, most int) curve {
	every := max((len(t.Low)+most-1)/most, 1)
	c := curve{Channel: t.Channel + 1, Start: instant(f.Start), Step: instant(float64(every) * f.Step)}
	for part := range slices.Chunk(t.Low, every) {
		a, b := float64(slices.Min(part))*t.Scale+t.Offset, float64(slices.Max(part))*t.Scale+t.Offset
		c.Low = append(c.Low, number(min(a, b)))
		if every > 1 {
			c.High = append(c.High, number(max(a, b)))
		}
	}
	return c
}
