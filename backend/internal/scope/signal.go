package scope

import "math"

// jitter is how far the converter's steps wander by themselves. An edge
// counts only if the signal was at least this far on the other side before.
const jitter = 1.5

// edges calls found with the place of every edge through level, between two
// samples if need be. It stops when found returns false.
func edges(x []byte, level float64, rising bool, gap float64, found func(at float64) bool) {
	sign := 1.0
	if !rising {
		sign = -1
	}
	armed := false
	for i, b := range x {
		v := sign * (float64(b) - level)
		if v <= -gap {
			armed = true
		} else if armed && v >= 0 {
			armed = false
			at := float64(i)
			if before := sign * (float64(x[i-1]) - level); v > before {
				at -= v / (v - before)
			}
			if !found(at) {
				return
			}
		}
	}
}

// hysteresis is how far a signal has to be on the other side of the level
// before an edge counts: a tenth of its swing, so that noise on a slow falling
// slope is not taken for a rising edge. Near the end of the swing there is
// less room.
func (s stats) hysteresis(level float64, rising bool) float64 {
	room := level - float64(s.low)
	if !rising {
		room = float64(s.high) - level
	}
	return max(jitter, min(float64(s.high-s.low)/10, room/2))
}

// trigger finds the first edge that has as many samples before and after it
// as asked for.
func trigger(x []byte, level float64, rising bool, gap, before, after float64) (at float64, ok bool) {
	edges(x, level, rising, gap, func(e float64) bool {
		if e < before {
			return true
		}
		if e+after <= float64(len(x)-1) {
			at, ok = e, true
		}
		return false
	})
	return at, ok
}

// stats describe a signal in steps of the converter.
type stats struct {
	low, high       byte
	mean, deviation float64
	// period in samples, 0 without one; duty is the share of time above the
	// middle.
	period, duty float64
}

func measure(x []byte) stats {
	s := stats{low: 255}
	if len(x) == 0 {
		return stats{}
	}
	var count [256]int
	for _, b := range x {
		count[b]++
	}
	sum := 0.0
	for v, n := range count {
		if n == 0 {
			continue
		}
		s.low, s.high = min(s.low, byte(v)), max(s.high, byte(v))
		sum += float64(v) * float64(n)
	}
	s.mean = sum / float64(len(x))
	for v, n := range count {
		d := float64(v) - s.mean
		s.deviation += d * d * float64(n)
	}
	s.deviation = math.Sqrt(s.deviation / float64(len(x)))

	// Below this it cannot be told from noise.
	swing := float64(s.high) - float64(s.low)
	if swing < 6 {
		return s
	}
	half := (float64(s.high) + float64(s.low)) / 2
	gap := max(jitter, swing/8)
	first, last, n := 0.0, 0.0, 0
	edges(x, half, true, gap, func(at float64) bool {
		if n == 0 {
			first = at
		}
		last = at
		n++
		return true
	})
	if n < 2 {
		return s
	}
	s.period = (last - first) / float64(n-1)
	above := 0
	for _, b := range x[int(math.Ceil(first)) : int(last)+1] {
		if float64(b) >= half {
			above++
		}
	}
	s.duty = min(float64(above)/(last-first), 1)
	return s
}
