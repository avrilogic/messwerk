// Package mcp gives the multimeter to agents.
package mcp

import (
	"cmp"
	"context"
	"time"
	"uuid"

	"messwerk/internal/kernel"
	"messwerk/internal/meter"
	"messwerk/internal/platform/mcpx"
)

type tools struct{ *meter.Service }

// Register adds the tools of the multimeter.
func Register(s *mcpx.Server, m *meter.Service) {
	t := tools{m}
	mcpx.Read(s, "meter_read", "Read the multimeter: the next reading, or every reading of some seconds with minimum, maximum and mean. "+
		"Values are in V, A, Ω, F or °C; null means overload (the display shows OL). There are about two readings a second.", t.read)
	mcpx.Operate(s, "meter_set", "Switch the multimeter to another kind of measurement or range and return the first reading after it. This takes two to four seconds. "+
		"For current the red lead has to be moved to another socket by a person first. It also sets how often a reading goes into recordings.", t.set)
	mcpx.Operate(s, "meter_record", "Start or stop a recording of the multimeter. It goes on by itself, also for days; for a long one set a longer interval with meter_set first.", t.record)
	mcpx.Read(s, "meter_recordings", "List the newest recordings of the multimeter, or read one of them.", t.recordings)
}

type reading struct {
	At       time.Time      `json:"at"`
	Function meter.Function `json:"function"`
	Value    *float64       `json:"value"`
	Display  string         `json:"display"`
	Range    string         `json:"range,omitempty"`
	Auto     bool           `json:"auto_range"`
	Relative bool           `json:"relative,omitempty"`
}

func toReading(r *meter.Reading) reading {
	o := reading{At: r.At, Function: r.Function, Display: r.Text + " " + r.Unit, Range: r.Range, Auto: r.AutoRange, Relative: r.Relative}
	if !r.Overload {
		o.Value = &r.Value
	}
	return o
}

type point struct {
	// S is the time in seconds since the first one.
	S float64  `json:"s"`
	V *float64 `json:"v"`
}

type curve struct {
	Count  int     `json:"count"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
	Mean   float64 `json:"mean"`
	Points []point `json:"points"`
}

// toCurve sums up every point and keeps at most that many of them.
func toCurve(list []meter.Point, most int) *curve {
	c := curve{Count: len(list)}
	n, every := 0, (len(list)+most-1)/max(most, 1)
	for i, p := range list {
		if !p.Overload {
			if n == 0 {
				c.Min, c.Max = p.Value, p.Value
			}
			c.Min, c.Max = min(c.Min, p.Value), max(c.Max, p.Value)
			c.Mean += p.Value
			n++
		}
		if i%max(every, 1) != 0 {
			continue
		}
		o := point{S: float64(p.At.Sub(list[0].At).Milliseconds()) / 1000}
		if !p.Overload {
			o.V = new(p.Value)
		}
		c.Points = append(c.Points, o)
	}
	c.Mean /= float64(max(n, 1))
	return &c
}

type readIn struct {
	Seconds float64 `json:"seconds,omitempty" jsonschema:"collect readings for so long, up to 60; leave it out for the next reading"`
}

type readOut struct {
	reading
	During *curve `json:"during,omitempty"`
}

func (t tools) read(ctx context.Context, in readIn) (any, error) {
	if !(in.Seconds >= 0 && in.Seconds <= 60) {
		return nil, kernel.Fail(kernel.Invalid, "seconds goes from 0 to 60")
	}
	changed, end := t.Watch()
	defer end()
	var (
		seen = t.View().Reading
		over = time.After(time.Duration(in.Seconds * float64(time.Second)))
		late = time.NewTimer(5 * time.Second)
		list []meter.Point
	)
	for {
		v := t.View()
		if !v.Status.Ready {
			return nil, kernel.Fail(kernel.Precondition, "%s", cmp.Or(v.Status.Problem, "the multimeter is not ready"))
		}
		if r := v.Reading; r != nil && r != seen {
			seen = r
			late.Reset(5 * time.Second)
			if in.Seconds == 0 {
				return readOut{reading: toReading(r)}, nil
			}
			list = append(list, meter.Point{At: r.At, Value: r.Value, Overload: r.Overload})
		}
		select {
		case <-changed:
		case <-over:
			if in.Seconds > 0 && len(list) > 0 {
				return readOut{toReading(seen), toCurve(list, 200)}, nil
			}
			over = nil // wait for the first reading at least
			in.Seconds = 0
		case <-late.C:
			return nil, kernel.Fail(kernel.Precondition, "the multimeter sends no readings")
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

type setIn struct {
	Function meter.Function `json:"function,omitempty" jsonschema:"volt_dc, volt_ac, milliamp_dc, milliamp_ac, amp_dc, amp_ac, ohm, continuity, diode, capacitance or temperature; leave it out to keep it"`
	Range    string         `json:"range,omitempty" jsonschema:"volt: 60 mV, 600 mV, 6 V, 60 V, 600 V (dc also 800 V); milliamp: 60 mA, 600 mA; ohm: 600 Ω, 6 kΩ, 60 kΩ, 600 kΩ, 6 MΩ, 60 MΩ; leave it out for automatic"`
	Relative *bool          `json:"relative,omitempty" jsonschema:"true: count from the present value on; false: from zero again"`
	Interval *int           `json:"interval_s,omitempty" jsonschema:"seconds between two points of the curve and of recordings, up to 86400; 0 for every reading, about two a second. Not while a recording runs"`
}

func (t tools) set(ctx context.Context, in setIn) (any, error) {
	if in.Function != "" || in.Range != "" {
		if in.Function == "" {
			if v := t.View(); v.Reading != nil {
				in.Function = v.Reading.Function
			}
		}
		if err := t.Select(ctx, in.Function, in.Range); err != nil {
			return nil, err
		}
	}
	if in.Relative != nil {
		if err := t.Relative(ctx, *in.Relative); err != nil {
			return nil, err
		}
	}
	if in.Interval != nil {
		if err := t.SetInterval(time.Duration(*in.Interval) * time.Second); err != nil {
			return nil, err
		}
	}
	return t.read(ctx, readIn{})
}

type recording struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Function meter.Function `json:"function"`
	State    meter.State    `json:"state"`
	Interval int            `json:"interval_s"`
	Started  time.Time      `json:"started"`
	Ended    *time.Time     `json:"ended,omitempty"`
	Curve    *curve         `json:"curve,omitempty"`
}

func toRecording(d meter.Data) recording {
	r := recording{ID: d.ID.String(), Name: d.Name, Function: d.Function, State: d.State, Interval: int(d.Interval / time.Second), Started: d.StartedAt}
	if !d.EndedAt.IsZero() {
		r.Ended = &d.EndedAt
	}
	return r
}

type recordIn struct {
	Action string `json:"action" jsonschema:"start or stop"`
	Name   string `json:"name,omitempty" jsonschema:"what the new recording is called"`
}

func (t tools) record(_ context.Context, in recordIn) (any, error) {
	switch in.Action {
	case "start":
		r, err := t.Start(in.Name)
		if err != nil {
			return nil, err
		}
		return toRecording(r.Data()), nil
	case "stop":
		run := t.View().Running
		if run == nil {
			return nil, kernel.Fail(kernel.Precondition, "no recording is running")
		}
		r, err := t.Stop(run.ID)
		if err != nil {
			return nil, err
		}
		return toRecording(r.Data()), nil
	}
	return nil, kernel.Fail(kernel.Invalid, "action is start or stop")
}

type recordingsIn struct {
	ID     string `json:"id,omitempty" jsonschema:"read this one; leave it out for the list"`
	Points int    `json:"points,omitempty" jsonschema:"how many points of the curve to return, up to 5000; 200 if left out"`
}

func (t tools) recordings(_ context.Context, in recordingsIn) (any, error) {
	if in.ID == "" {
		rows, _, err := t.List(uuid.Nil(), 0)
		list := []recording{}
		for _, r := range rows {
			list = append(list, toRecording(r.Data))
		}
		return map[string]any{"recordings": list}, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, kernel.Fail(kernel.NotFound, "there is no such recording")
	}
	r, list, err := t.Get(id)
	if err != nil {
		return nil, err
	}
	o := toRecording(r.Data())
	o.Curve = toCurve(list, min(max(cmp.Or(in.Points, 200), 1), 5000))
	return o, nil
}
