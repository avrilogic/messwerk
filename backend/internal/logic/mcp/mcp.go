// Package mcp gives the logic analyzer to agents.
package mcp

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"messwerk/internal/kernel"
	"messwerk/internal/logic"
	"messwerk/internal/platform/mcpx"
)

type tools struct{ *logic.Service }

// Register adds the tools of the logic analyzer.
func Register(s *mcpx.Server, l *logic.Service) {
	t := tools{l}
	mcpx.Operate(s, "logic_capture", "Record digital signals with the logic analyzer (3.3 V or 5 V logic, channels 0 to 15) and sum up what happened on each channel: "+
		"edges, shortest pulse, usual frequency. Take at least four samples per bit of the fastest signal, better ten. "+
		"With a trigger it waits for an edge; start the capture first and make the event happen then. Only the last capture is kept. "+
		"Go on with logic_decode for UART, I²C and SPI, or with logic_read for the edges of any other protocol.", t.take)
	mcpx.Read(s, "logic_read", "Say what the logic analyzer does, wait for a capture that runs, sum up the last one, and return the edges of a channel as numbers. "+
		"Times are in seconds from the trigger, or from the start without one.", t.read)
	mcpx.Read(s, "logic_decode", "Decode UART, I²C or SPI in the last capture. One line per message, with its time in seconds and its bytes in hex.", t.decode)
}

type channel struct {
	Channel int    `json:"channel"`
	Start   string `json:"starts"`
	Edges   int    `json:"edges"`
	// Seconds and hertz.
	Shortest  *number `json:"shortest_pulse_s,omitempty"`
	Frequency *number `json:"usual_frequency_hz,omitempty"`
	High      number  `json:"share_high"`
}

type number float64

func (n number) MarshalJSON() ([]byte, error) {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(float64(n), 'g', 4, 64), 64)
	return strconv.AppendFloat(nil, r, 'g', -1, 64), nil
}

type summary struct {
	Number    int       `json:"number"`
	At        time.Time `json:"at"`
	Rate      int       `json:"samples_per_s"`
	From      number    `json:"from_s"`
	To        number    `json:"to_s"`
	Triggered bool      `json:"triggered"`
	Cut       string    `json:"cut,omitempty"`
	Active    []channel `json:"active"`
	// Channels on which nothing happened.
	Low  []int `json:"always_low,omitempty"`
	High []int `json:"always_high,omitempty"`
}

func sum(c *logic.Capture) summary {
	s := summary{
		Number: c.Number, At: c.At, Rate: c.Settings.Rate, From: number(c.Seconds(0)), To: number(c.Seconds(c.Samples)),
		Triggered: c.Trigger != nil, Active: []channel{},
	}
	if c.Cut {
		s.Cut = "the connection could not keep up, so the end is missing; take fewer samples per second or a shorter capture"
	}
	rate := float64(c.Settings.Rate)
	for _, a := range c.Activity() {
		switch {
		case a.Edges > 0:
			x := channel{Channel: a.Channel, Start: level(a.First), Edges: a.Edges, High: number(a.High)}
			if a.Shortest > 0 {
				x.Shortest = new(number(float64(a.Shortest) / rate))
			}
			if a.Period > 0 {
				x.Frequency = new(number(rate / float64(a.Period)))
			}
			s.Active = append(s.Active, x)
		case a.First:
			s.High = append(s.High, a.Channel)
		default:
			s.Low = append(s.Low, a.Channel)
		}
	}
	return s
}

func level(high bool) string {
	if high {
		return "high"
	}
	return "low"
}

type takeIn struct {
	Stop     bool    `json:"stop,omitempty" jsonschema:"only end the capture that runs"`
	Channels []int   `json:"channels,omitempty" jsonschema:"0 to 15; 0 to 7 if left out; leave out what is not connected, it only brings noise"`
	Rate     int     `json:"samples_per_s,omitempty" jsonschema:"20000, 25000, 50000, 100000, 200000, 250000, 500000, 1000000, 2000000, 3000000, 4000000, 6000000, 8000000, 12000000, 16000000 or 24000000; with channels 8 to 15 up to 12000000; 4000000 if left out"`
	Length   float64 `json:"length_s,omitempty" jsonschema:"how long to record; up to 16 million samples; 1 if left out"`
	Trigger  *struct {
		Channel int    `json:"channel"`
		Edge    string `json:"edge" jsonschema:"rising, falling or either"`
	} `json:"trigger,omitempty" jsonschema:"start with this edge; without a trigger the recording starts at once"`
	Before *float64 `json:"before,omitempty" jsonschema:"share of the recording that lies before the trigger, 0 to 0.9; 0.1 if left out"`
	Wait   float64  `json:"wait_s,omitempty" jsonschema:"how long to wait for the end, up to 50; 10 if left out; the capture goes on after that"`
}

func (t tools) take(ctx context.Context, in takeIn) (any, error) {
	if in.Stop {
		t.Stop()
		return t.finished(ctx, 2)
	}
	set := logic.Defaults()
	set.Rate = cmp.Or(in.Rate, set.Rate)
	if in.Length != 0 {
		set.Length = time.Duration(min(max(in.Length, 0), 1e6) * float64(time.Second))
	}
	if len(in.Channels) > 0 {
		set.Channels = 0
		for _, ch := range in.Channels {
			if ch < 0 || ch >= logic.Channels {
				return nil, kernel.Fail(kernel.Invalid, "the channels go from 0 to 15")
			}
			set.Channels |= 1 << ch
		}
	}
	if in.Trigger != nil {
		set.Trigger = logic.Trigger{Edge: logic.Edge(in.Trigger.Edge), Channel: in.Trigger.Channel}
		if set.Trigger.Edge == logic.None {
			return nil, kernel.Fail(kernel.Invalid, "the trigger waits for a rising or a falling edge, or for either")
		}
	}
	if in.Before != nil {
		set.Before = *in.Before
	}
	if err := t.Start(set); err != nil {
		return nil, err
	}
	return t.finished(ctx, cmp.Or(in.Wait, 10))
}

type state struct {
	Doing   string   `json:"doing"`
	Capture *summary `json:"capture,omitempty"`
}

// finished waits for the end of a capture that runs.
func (t tools) finished(ctx context.Context, seconds float64) (any, error) {
	if !(seconds >= 0 && seconds <= 50) {
		return nil, kernel.Fail(kernel.Invalid, "wait_s goes up to 50")
	}
	changed, end := t.Watch()
	defer end()
	late := time.After(time.Duration(seconds * float64(time.Second)))
	for {
		v := t.View()
		switch {
		case !v.Status.Ready:
			return nil, kernel.Fail(kernel.Precondition, "%s", cmp.Or(v.Status.Problem, "the logic analyzer is not ready"))
		case v.State == logic.Idle && v.Problem != "":
			return nil, kernel.Fail(kernel.Precondition, "%s", v.Problem)
		case v.State == logic.Idle:
			s := state{Doing: "nothing"}
			if v.Capture != nil {
				s.Capture = new(sum(v.Capture))
			}
			return s, nil
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-late:
			if v.State == logic.Waiting {
				return state{Doing: "waiting for the trigger; it goes on, so make the event happen and call logic_read"}, nil
			}
			return state{Doing: fmt.Sprintf("recording, %.0f %% is there; call logic_read", v.Taken*100)}, nil
		}
	}
}

type span struct {
	From *float64 `json:"from_s,omitempty" jsonschema:"only from this time on"`
	To   *float64 `json:"to_s,omitempty" jsonschema:"only up to this time"`
}

func (s span) of(c *logic.Capture) (from, to int) {
	from, to = 0, c.Samples
	if s.From != nil {
		from = c.Sample(*s.From)
	}
	if s.To != nil {
		to = c.Sample(*s.To)
	}
	return from, to
}

type readIn struct {
	span
	Wait    float64 `json:"wait_s,omitempty" jsonschema:"how long to wait for a capture that runs, up to 50; 10 if left out"`
	Channel *int    `json:"channel,omitempty" jsonschema:"return the edges of this channel"`
	Most    int     `json:"most,omitempty" jsonschema:"at most so many edges, up to 5000; 500 if left out"`
	Glitch  float64 `json:"ignore_shorter_s,omitempty" jsonschema:"leave out pulses shorter than this, e.g. 1e-7"`
}

type edges struct {
	Channel int      `json:"channel"`
	Rises   bool     `json:"first_rises"`
	At      []string `json:"at_s"`
	More    bool     `json:"more,omitempty"`
}

func (t tools) read(ctx context.Context, in readIn) (any, error) {
	now, err := t.finished(ctx, cmp.Or(in.Wait, 10))
	if err != nil || in.Channel == nil {
		return now, err
	}
	c, err := t.Capture(0)
	if err != nil {
		return nil, err
	}
	w, err := c.Wave(*in.Channel, int(min(max(in.Glitch, 0), 1)*float64(c.Settings.Rate)+0.5))
	if err != nil {
		return nil, err
	}
	from, to := in.of(c)
	o := edges{Channel: *in.Channel, At: []string{}}
	for i, e := range w.Edges {
		if e < from || e >= to {
			continue
		}
		if len(o.At) == min(max(cmp.Or(in.Most, 500), 1), 5000) {
			o.More = true
			break
		}
		if len(o.At) == 0 {
			o.Rises = w.Level(w.Edges[i])
		}
		o.At = append(o.At, instant(c, e))
	}
	return map[string]any{"capture": c.Number, "edges": o}, nil
}

// instant writes a time as exactly as it was sampled.
func instant(c *logic.Capture, sample int) string {
	digits := len(strconv.Itoa(c.Settings.Rate))
	return strconv.FormatFloat(c.Seconds(sample), 'f', digits, 64)
}

type decodeIn struct {
	span
	Protocol string  `json:"protocol" jsonschema:"uart, i2c or spi"`
	Most     int     `json:"most,omitempty" jsonschema:"at most so many messages, up to 2000; 200 if left out"`
	Glitch   float64 `json:"ignore_shorter_s,omitempty" jsonschema:"leave out pulses shorter than this, e.g. 1e-7"`

	Data   *int    `json:"data,omitempty" jsonschema:"uart: its channel; i2c: the channel of SDA"`
	Clock  *int    `json:"clock,omitempty" jsonschema:"i2c: the channel of SCL; spi: the channel of the clock"`
	Baud   float64 `json:"baud,omitempty" jsonschema:"uart: found out if left out"`
	Bits   int     `json:"bits,omitempty" jsonschema:"uart: 5 to 9; spi: 1 to 32 per word; 8 if left out"`
	Parity string  `json:"parity,omitempty" jsonschema:"uart: none, even or odd; none if left out"`
	Invert bool    `json:"invert,omitempty" jsonschema:"uart: the line rests at low level"`

	MOSI     *int `json:"mosi,omitempty" jsonschema:"spi: channel of the data from the controller"`
	MISO     *int `json:"miso,omitempty" jsonschema:"spi: channel of the data to the controller"`
	Select   *int `json:"select,omitempty" jsonschema:"spi: channel of chip select; without it a pause of the clock ends a message"`
	High     bool `json:"select_high,omitempty" jsonschema:"spi: the device is chosen at high level"`
	Mode     int  `json:"mode,omitempty" jsonschema:"spi: 0 to 3"`
	LSBFirst bool `json:"lsb_first,omitempty" jsonschema:"spi: the lowest bit comes first"`
}

func (in decodeIn) decoder() (logic.Decoder, error) {
	need := func(ch *int, what string) (int, error) {
		if ch == nil {
			return 0, kernel.Fail(kernel.Invalid, "%s needs the channel %q", in.Protocol, what)
		}
		return *ch, nil
	}
	glitch := time.Duration(min(max(in.Glitch, 0), 10) * float64(time.Second))
	bits := cmp.Or(in.Bits, 8)
	switch in.Protocol {
	case "uart":
		data, err := need(in.Data, "data")
		return logic.UART{Channel: data, Baud: in.Baud, Bits: bits, Parity: logic.Parity(cmp.Or(in.Parity, "none")), Invert: in.Invert, Glitch: glitch}, err
	case "i2c":
		data, err := need(in.Data, "data")
		if err != nil {
			return nil, err
		}
		clock, err := need(in.Clock, "clock")
		return logic.I2C{Clock: clock, Data: data, Glitch: glitch}, err
	case "spi":
		clock, err := need(in.Clock, "clock")
		return logic.SPI{
			Clock: clock, Out: in.MOSI, In: in.MISO, Select: in.Select, SelectHigh: in.High, Mode: in.Mode, Bits: bits, LSBFirst: in.LSBFirst, Glitch: glitch,
		}, err
	}
	return nil, kernel.Fail(kernel.Invalid, "the protocol is uart, i2c or spi")
}

// mostWords keep an answer readable.
const mostWords = 4000

type decodeOut struct {
	Capture int     `json:"capture"`
	Baud    float64 `json:"baud,omitempty"`
	Found   int     `json:"messages_in_all"`
	// Next is where to go on if this is not everything.
	Next  string   `json:"next_from_s,omitempty"`
	Lines []string `json:"lines"`
}

func (t tools) decode(_ context.Context, in decodeIn) (any, error) {
	c, err := t.Capture(0)
	if err != nil {
		return nil, err
	}
	d, err := in.decoder()
	if err != nil {
		return nil, err
	}
	list, found, err := d.Decode(c)
	if err != nil {
		return nil, err
	}
	from, to := in.of(c)
	o := decodeOut{Capture: c.Number, Baud: found.Baud, Found: len(list), Lines: []string{}}
	words, most := 0, min(max(cmp.Or(in.Most, 200), 1), 2000)
	for _, m := range list {
		if m.End < from || m.Start >= to {
			continue
		}
		for i := range m.Words {
			m.Words[i] = slices.DeleteFunc(slices.Clone(m.Words[i]), func(w logic.Word) bool { return w.End < from || w.Start >= to })
			if room := mostWords - words; len(m.Words[i]) > room {
				o.Next = instant(c, m.Words[i][room].Start)
				m.Words[i] = m.Words[i][:room]
			}
		}
		words += max(len(m.Words[0]), len(m.Words[1]))
		if len(o.Lines) == most {
			o.Next = instant(c, m.Start)
		} else if len(m.Words[0])+len(m.Words[1]) > 0 {
			o.Lines = append(o.Lines, instant(c, m.Start)+"  "+line(in.Protocol, cmp.Or(in.Bits, 8), m))
		}
		if o.Next != "" {
			break
		}
	}
	return o, nil
}

func line(protocol string, bits int, m logic.Message) string {
	var s string
	switch protocol {
	case "uart":
		s = hex(m.Words[0], bits) + "  " + strconv.Quote(text(m.Words[0]))
	case "i2c":
		a, data := m.Words[0][0], m.Words[0][1:]
		to := "write"
		if a.Value&1 == 1 {
			to = "read"
			// The last byte of a read is refused to end it; that is usual.
			if n := len(data); n > 0 {
				data[n-1].Refused = false
			}
		}
		s = fmt.Sprintf("%s %02X: %s", to, a.Value>>1, hex(data, 8))
		if a.Refused {
			s = fmt.Sprintf("%s %02X: nobody answers", to, a.Value>>1)
		}
		if m.Repeated {
			s = "(without a stop before) " + s
		}
	case "spi":
		var parts []string
		for i, name := range []string{"mosi", "miso"} {
			if m.Words[i] != nil {
				parts = append(parts, name+" "+hex(m.Words[i], bits))
			}
		}
		s = strings.Join(parts, "  ")
	}
	if m.Open {
		s += "  (the capture ends here)"
	}
	return s
}

func hex(words []logic.Word, bits int) string {
	list := make([]string, len(words))
	for i, w := range words {
		list[i] = fmt.Sprintf("%0*X", (bits+3)/4, w.Value)
		if w.Refused {
			list[i] += "(refused)"
		}
		if w.Problem != "" {
			list[i] += "(" + w.Problem + ")"
		}
	}
	return strings.Join(list, " ")
}

func text(words []logic.Word) string {
	b := make([]byte, len(words))
	for i, w := range words {
		b[i] = byte(w.Value)
	}
	return string(b)
}
