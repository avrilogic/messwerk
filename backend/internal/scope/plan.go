package scope

import (
	"math"
	"time"
)

// Range is an input range of the instrument: ±5 V divided by its number.
type Range int

// Ranges from coarse to fine.
var Ranges = []Range{1, 2, 5, 10}

// Full is the highest voltage of the range.
func (r Range) Full() float64 { return 5 / float64(r) }

// perCount is the voltage of one step of the converter. Its 256 steps cover
// a little more than the range, ±5.12 V.
func (r Range) perCount() float64 { return 5.12 / 128 / float64(r) }

// middle is what the converter says at 0 V, apart from its offset.
const middle = 128

// rates in samples per second, highest first. Two channels share the way to
// the computer, so together they can go half as fast.
var rates = []int{30e6, 24e6, 16e6, 12e6, 8e6, 4e6, 2e6, 1e6, 500e3, 200e3, 100e3}

const (
	maxRateBoth = 16e6
	// maxScreen is how many samples a screen holds at most. Twice that has to
	// come over the network for every picture.
	maxScreen = 25_000
	// rollFrom is where waiting for a full picture would take too long.
	rollFrom = 50 * time.Millisecond
	rollRate = 100_000
)

// Plan says how to sample.
type Plan struct {
	// Rate in samples per second.
	Rate   int
	Ranges [Channels]Range
	// Both samples both channels; otherwise only the first.
	Both bool
	// Samples per channel.
	Samples int
}

func (s Settings) rolls() bool { return s.TimePerDiv >= rollFrom }

// plan picks the finest sampling that fits.
func (s Settings) plan() Plan {
	p := Plan{Both: s.Channels[1].On}
	for i, c := range s.Channels {
		// What the screen shows, seen from 0 V.
		need := min(c.VoltsPerDiv*(Rows/2+math.Abs(c.Position)), Ranges[0].Full())
		for _, r := range Ranges {
			if r.Full() >= need {
				p.Ranges[i] = r
			}
		}
	}
	if s.rolls() {
		p.Rate = rollRate
		p.Samples = int(s.screen().Seconds() * rollRate)
		return p
	}
	for _, r := range rates {
		p.Rate = r
		if (!p.Both || r <= maxRateBoth) && s.screen().Seconds()*float64(r) <= maxScreen {
			break
		}
	}
	// Twice the screen: wherever the trigger is, a whole screen lies around it.
	p.Samples = max(2*int(math.Ceil(s.screen().Seconds()*float64(p.Rate)))+1024, 4096)
	return p
}
