package meter

import (
	"slices"
	"testing"
	"time"
)

// A real meter is never quite on time.
func TestPaceKeepsToTheClock(t *testing.T) {
	zero := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	at := func(ms int) time.Time { return zero.Add(time.Duration(ms) * time.Millisecond) }
	for name, c := range map[string]struct {
		every time.Duration
		at    []int
		want  []int
	}{
		"every reading":           {0, []int{0, 490, 1010, 1020}, []int{0, 490, 1010, 1020}},
		"a little early or late":  {time.Second, []int{0, 498, 996, 1494, 1992, 2510, 3008}, []int{0, 996, 1992, 3008}},
		"goes on after a break":   {time.Second, []int{0, 500, 9300, 9800, 10300}, []int{0, 9300, 10300}},
		"the clock was set back":  {time.Minute, []int{0, 500, -3600_000, -3599_500, -3540_000}, []int{0, -3600_000, -3540_000}},
		"every reading, set back": {0, []int{0, -5000, -4500}, []int{0, -5000, -4500}},
	} {
		p := pace{every: c.every}
		var got []int
		for _, ms := range c.at {
			if p.takes(at(ms)) {
				got = append(got, ms)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
