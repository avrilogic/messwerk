package scope

import "math"

// Samples are what the instrument measured: one byte per sample, 0 to 255
// over the range, nil for a channel that was not sampled.
type Samples struct {
	Rate int
	Data [Channels][]byte
}

// Zeros are the offsets of the inputs in steps of the converter.
type Zeros [Channels]map[Range]float64

// Measurements describe the signal of a channel, in volts at the probe's tip.
type Measurements struct {
	Min, Max, Mean, RMS float64
	// Frequency is 0 without a recognisable period.
	Frequency, Duty float64
	Clipped         bool
}

// Trace is the line of one channel. Volts are sample*Scale + Offset.
type Trace struct {
	Channel int
	// Low has one sample per point; with High set, Low and High are the lowest
	// and the highest sample of each point.
	Low, High     []byte
	Scale, Offset float64
	Measurements  Measurements
}

// Frame is one picture.
type Frame struct {
	// Start is the time of the first point in seconds, seen from the trigger;
	// when rolling, seen from the newest sample.
	Start, Step float64
	SampleRate  int
	Triggered   bool
	Rolling     bool
	Traces      []Trace

	// first is the sample of the capture with which the picture begins.
	first int
}

// points on the screen are at most this many, about one per pixel.
const points = 1200

// lens turns the samples of a channel into volts.
func (s Settings) lens(p Plan, z Zeros, ch int, st stats) (scale, offset float64) {
	c := s.Channels[ch]
	scale = p.Ranges[ch].perCount() * float64(c.Probe)
	if c.Invert {
		scale = -scale
	}
	zero := middle + z[ch][p.Ranges[ch]]
	if c.AC {
		zero = st.mean
	}
	return scale, -zero * scale
}

func volts(st stats, scale, offset float64, rate int) Measurements {
	m := Measurements{
		Min: float64(st.low)*scale + offset, Max: float64(st.high)*scale + offset, Mean: st.mean*scale + offset,
		Duty: st.duty, Clipped: st.low == 0 || st.high == 255,
	}
	if scale < 0 {
		m.Min, m.Max = m.Max, m.Min
		if st.period > 0 {
			m.Duty = 1 - st.duty
		}
	}
	m.RMS = math.Hypot(m.Mean, st.deviation*scale)
	if st.period > 0 {
		m.Frequency = float64(rate) / st.period
	}
	return m
}

// squeeze makes at most points out of x, each the lowest and highest of its
// samples, so that a short spike does not get lost.
func squeeze(x []byte) (low, high []byte) {
	if len(x) <= 2*points {
		return x, nil
	}
	low, high = make([]byte, points), make([]byte, points)
	for i := range points {
		part := x[i*len(x)/points : (i+1)*len(x)/points]
		l, h := part[0], part[0]
		for _, b := range part[1:] {
			l, h = min(l, b), max(h, b)
		}
		low[i], high[i] = l, h
	}
	return low, high
}

// frame builds the picture around a trigger. ok is false if nothing triggered.
func (s Settings) frame(p Plan, x Samples, z Zeros) (f Frame, ok bool) {
	f = Frame{SampleRate: x.Rate, Rolling: s.rolls()}
	var st [Channels]stats
	total := 0
	for ch := range Channels {
		if s.Channels[ch].On && x.Data[ch] != nil {
			st[ch] = measure(x.Data[ch])
			total = len(x.Data[ch])
		}
	}
	rate := float64(x.Rate)
	screen := s.screen().Seconds() * rate
	at := float64(total) // when rolling, the newest sample
	first := 0
	if !f.Rolling {
		before := screen * s.Trigger.Position
		at = float64(total) / 2
		if data := x.Data[s.Trigger.Source]; data != nil && s.Channels[s.Trigger.Source].On {
			seen := st[s.Trigger.Source]
			scale, offset := s.lens(p, z, s.Trigger.Source, seen)
			rising := (s.Trigger.Slope == Rising) == (scale > 0)
			level := (s.Trigger.Level - offset) / scale
			if e, found := trigger(data, level, rising, seen.hysteresis(level, rising), before, screen-before); found {
				at, f.Triggered = e, true
			}
		}
		if !f.Triggered {
			at = math.Max(at, before) // the middle, as long as the screen fits
		}
		first = max(int(math.Floor(at-before)), 0)
	}
	last := min(first+int(math.Ceil(screen))+2, total)
	if f.Rolling {
		last = total
	}
	for ch := range Channels {
		if !s.Channels[ch].On || x.Data[ch] == nil {
			continue
		}
		scale, offset := s.lens(p, z, ch, st[ch])
		t := Trace{Channel: ch, Scale: scale, Offset: offset, Measurements: volts(st[ch], scale, offset, x.Rate)}
		t.Low, t.High = squeeze(x.Data[ch][first:last])
		if n := len(t.Low); n > 0 {
			f.Step = float64(last-first) / float64(n) / rate
		}
		f.Traces = append(f.Traces, t)
	}
	f.Start, f.first = (float64(first)-at)/rate, first
	return f, f.Triggered || f.Rolling
}
