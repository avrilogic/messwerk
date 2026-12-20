package video

import (
	"slices"
	"time"
)

// The picture is compared by the mean brightness of these fields. A field
// averages two thousand pixels of a TV picture, so noise, even snow without
// a signal, hardly moves it.
const (
	columns = 16
	rows    = 12
)

// grid is the brightness of the fields, 0 to 255.
type grid [columns * rows]float64

// Changes says how much must move before the picture counts as changed.
type Changes string

const (
	SmallChanges  Changes = "small"
	NormalChanges Changes = "normal"
	LargeChanges  Changes = "large"
)

// A change is when this many fields differ by at least this much. More than
// one, because the counter of a video recorder goes on over a still picture.
type threshold struct {
	fields     int
	brightness float64
}

var thresholds = map[Changes]threshold{
	SmallChanges:  {1, 3},
	NormalChanges: {5, 6},
	LargeChanges:  {10, 12},
}

// watch finds out since when a picture is still.
type watch struct {
	seen  bool
	last  grid // at the last change
	since time.Time
	// Movement compares the present picture with the last change: from 1 on
	// it is the next one.
	movement float64
}

// look compares with the picture of the last change and not with the one
// before, so a slow movement is found, too.
func (w *watch) look(g grid, t threshold, now time.Time) {
	var diff [len(g)]float64
	for i := range g {
		diff[i] = max(g[i]-w.last[i], w.last[i]-g[i])
	}
	slices.Sort(diff[:])
	w.movement = diff[len(diff)-t.fields] / t.brightness
	if !w.seen || w.movement >= 1 {
		w.seen, w.last, w.since = true, g, now
	}
}

// still returns for how long nothing has changed. Without any picture yet,
// that is since the beginning.
func (w *watch) still(now time.Time) time.Duration { return now.Sub(w.since) }
