package scope

import (
	"math"

	"messwerk/internal/kernel"
)

// look is what both channels showed in the widest range at one rate.
type look struct {
	rate     int
	channels [Channels]stats
}

// auto chooses settings for the signals that were seen. Probe factors and
// inversion stay, they describe what is connected.
func (s Settings) auto(looks []look, z Zeros) (Settings, error) {
	var best [Channels]look // the look that tells most about each channel
	source, count := -1, 0
	swing := [Channels]float64{}
	for ch := range Channels {
		for _, l := range looks {
			st := l.channels[ch]
			if best[ch].rate == 0 || best[ch].channels[ch].period == 0 && st.period > 0 {
				best[ch] = l
			}
			swing[ch] = max(swing[ch], float64(st.high)-float64(st.low))
		}
		// Six steps of the converter are 0.24 V; less is noise.
		if swing[ch] >= 6 {
			count++
			if source < 0 || swing[ch] > swing[source] {
				source = ch
			}
		}
	}
	if source < 0 {
		return s, kernel.Fail(kernel.Precondition, "no signal on either channel; it needs at least a quarter of a volt at the input")
	}
	for ch := range Channels {
		c := &s.Channels[ch]
		c.On = swing[ch] >= 6
		if !c.On {
			continue
		}
		c.AC = false
		st := best[ch].channels[ch]
		perCount := Ranges[0].perCount()
		zero := middle + z[ch][Ranges[0]]
		// Alone a signal may fill six fields, together each gets half.
		fields, middleOf := 6.0, 0.0
		if count == 2 {
			fields, middleOf = 3.5, 2-4*float64(ch)
		}
		c.VoltsPerDiv = VoltsPerDiv[len(VoltsPerDiv)-1]
		for i := len(VoltsPerDiv) - 1; i >= 0 && swing[ch]*perCount <= fields*VoltsPerDiv[i]; i-- {
			c.VoltsPerDiv = VoltsPerDiv[i]
		}
		center := ((float64(st.high)+float64(st.low))/2 - zero) * perCount
		if c.Invert {
			center = -center
		}
		// Half fields keep the zero line on the grid.
		c.Position = math.Round((middleOf-center/c.VoltsPerDiv)*2) / 2
		c.Position = max(-Rows/2, min(Rows/2, c.Position))
		if ch == source {
			s.Trigger.Level = center * float64(c.Probe)
		}
	}
	s.Trigger.Source, s.Trigger.Slope, s.Trigger.Mode, s.Trigger.Position = source, Rising, Auto, 0.5
	if st := best[source].channels[source]; st.period > 0 {
		period := st.period / float64(best[source].rate)
		for _, t := range TimesPerDiv {
			s.TimePerDiv = t
			// Two periods, but not two fields more for a hair's breadth.
			if t.Seconds()*Columns >= 1.95*period {
				break
			}
		}
	}
	return s, nil
}
