package video

import (
	"bytes"
	"image"
	"image/jpeg"
	"math/rand/v2"
	"testing"
	"time"

	"messwerk/internal/kernel"
)

var start = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// scene makes a YUYV frame; light says how bright a pixel is.
func scene(w, h int, light func(x, y int) float64) Frame {
	b := make([]byte, 0, 2*w*h)
	for y := range h {
		for x := range w {
			b = append(b, byte(min(max(light(x, y), 0), 255)), 128)
		}
	}
	return Frame{Format: "YUYV", Width: w, Height: h, Data: b}
}

func TestStillPicture(t *testing.T) {
	const w, h = 720, 576
	r := rand.New(rand.NewPCG(1, 2))
	noise := func(size float64) float64 { return r.NormFloat64() * size }
	blue := func(x, y int) float64 { return 40 + noise(8) }
	// counter is a blue picture with digits; width says which.
	counter := func(width int) func(x, y int) float64 {
		return func(x, y int) float64 {
			if x > 600 && x < 690 && y > 500 && y < 530 && x%9 < width {
				return 235
			}
			return blue(x, y)
		}
	}
	for _, c := range []struct {
		name    string
		first   func(x, y int) float64
		second  func(x, y int) float64
		changes Changes
		moved   bool
	}{
		{"noise of a tape", blue, blue, NormalChanges, false},
		{"snow without a signal", blue, func(x, y int) float64 { return 40 + noise(60)*0.3 }, NormalChanges, false},
		{"the recorder's counter", counter(3), counter(5), NormalChanges, false},
		{"a person moves", blue, func(x, y int) float64 {
			if x > 300 && x < 450 && y > 200 {
				return 110 + noise(8)
			}
			return blue(x, y)
		}, NormalChanges, true},
		{"a hand in a corner", blue, func(x, y int) float64 {
			if x < 60 && y < 60 {
				return 120
			}
			return blue(x, y)
		}, SmallChanges, true},
		{"the same, when only large changes count", blue, func(x, y int) float64 {
			if x < 60 && y < 60 {
				return 120
			}
			return blue(x, y)
		}, LargeChanges, false},
		{"another scene", blue, func(x, y int) float64 { return 90 + noise(8) }, LargeChanges, true},
	} {
		w1, err := scene(w, h, c.first).grid()
		if err != nil {
			t.Fatal(err)
		}
		w2, err := scene(w, h, c.second).grid()
		if err != nil {
			t.Fatal(err)
		}
		var x watch
		x.look(w1, thresholds[c.changes], start)
		x.look(w2, thresholds[c.changes], start.Add(10*time.Second))
		if moved := x.still(start.Add(10*time.Second)) == 0; moved != c.moved {
			t.Errorf("%s: moved %v, want %v (movement %.2f)", c.name, moved, c.moved, x.movement)
		}
	}
}

// Something that moves by less than a change each time still changes the
// picture in the end.
func TestSlowMovement(t *testing.T) {
	var w watch
	var g grid
	for i := range 20 {
		for j := range g {
			g[j] = float64(i)
		}
		w.look(g, thresholds[NormalChanges], start.Add(time.Duration(i)*time.Second))
	}
	if s := w.still(start.Add(19 * time.Second)); s != time.Second {
		t.Errorf("still for %v", s)
	}
}

func TestRule(t *testing.T) {
	fine := progress{ran: time.Hour, free: minFree}
	with := func(change func(*progress)) progress { p := fine; change(&p); return p }
	rule := Rule{Still: time.Minute, Changes: NormalChanges, Longest: 4 * time.Hour}
	for _, c := range []struct {
		name string
		rule Rule
		p    progress
		want Reason
	}{
		{"goes on", rule, fine, ""},
		{"still", rule, with(func(p *progress) { p.still = time.Minute }), StillFor},
		{"still, but just begun", rule, progress{ran: 10 * time.Second, still: time.Hour, free: minFree}, ""},
		{"still does not matter", Rule{Changes: NormalChanges}, with(func(p *progress) { p.still = time.Hour }), ""},
		{"long enough", rule, with(func(p *progress) { p.ran = 4 * time.Hour }), TooLong},
		{"disk", Rule{Changes: NormalChanges}, with(func(p *progress) { p.free-- }), DiskFull},
		{"device away", Rule{Changes: NormalChanges}, with(func(p *progress) { p.without = time.Minute }), Gone},
		{"device away for a moment", Rule{Changes: NormalChanges}, with(func(p *progress) { p.without = 50 * time.Second }), ""},
	} {
		if err := c.rule.check(); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if got := c.rule.over(c.p); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	for _, r := range []Rule{{}, {Still: time.Second, Changes: NormalChanges}, {Longest: 25 * time.Hour, Changes: NormalChanges}, {Still: -1, Changes: NormalChanges}} {
		if err := r.check(); !kernel.Is(err, kernel.Invalid) {
			t.Errorf("%+v: %v", r, err)
		}
	}
}

func TestPictures(t *testing.T) {
	const w, h = 64, 48
	left := func(x int) float64 {
		if x < w/2 {
			return 200
		}
		return 50
	}
	yuyv := scene(w, h, func(x, _ int) float64 { return left(x) })
	plane := make([]byte, 0, w*h)
	for i := 0; i < len(yuyv.Data); i += 2 {
		plane = append(plane, yuyv.Data[i])
	}
	uyvy := bytes.Clone(yuyv.Data)
	for i := 0; i < len(uyvy); i += 2 {
		uyvy[i], uyvy[i+1] = uyvy[i+1], uyvy[i]
	}
	noColour := bytes.Repeat([]byte{128}, w*h/2)
	frames := []Frame{
		yuyv,
		{Format: "UYVY", Width: w, Height: h, Data: uyvy},
		{Format: "NV12", Width: w, Height: h, Data: append(bytes.Clone(plane), noColour...)},
		{Format: "YU12", Width: w, Height: h, Data: append(bytes.Clone(plane), noColour...)},
		{Format: "GREY", Width: w, Height: h, Data: plane},
	}
	full, err := yuyv.encode(bothFields, 95)
	if err != nil {
		t.Fatal(err)
	}
	frames = append(frames, Frame{Format: "MJPG", Width: w, Height: h, Data: full})
	for _, f := range frames {
		g, err := f.grid()
		if err != nil || g[0] < 195 || g[0] > 218 || g[columns-1] < 36 || g[columns-1] > 55 {
			t.Errorf("%s: brightness %.0f and %.0f, %v", f.Format, g[0], g[columns-1], err)
		}
		for _, c := range []struct {
			name   string
			jpeg   func() ([]byte, error)
			height int
		}{
			{"whole", func() ([]byte, error) { return f.encode(bothFields, 90) }, h},
			{"one field", func() ([]byte, error) { return f.encode(oneField, 90) }, h / 2},
			{"photo", func() ([]byte, error) { return f.photo(true) }, h},
		} {
			b, err := c.jpeg()
			if err != nil {
				t.Errorf("%s %s: %v", f.Format, c.name, err)
				continue
			}
			want := c.height
			if f.Format == "MJPG" {
				want = h // goes through as it is
			}
			img, err := jpeg.Decode(bytes.NewReader(b))
			if err != nil || img.Bounds() != image.Rect(0, 0, w, want) {
				t.Errorf("%s %s: %v %v", f.Format, c.name, img.Bounds(), err)
				continue
			}
			// 200 of 16 to 235; grey and JPEG are as they are.
			light := uint32(214)
			if f.Format == "GREY" {
				light = 200
			}
			if r, _, _, _ := img.At(5, 5).RGBA(); r>>8 < light-3 || r>>8 > light+3 {
				t.Errorf("%s %s: left is %d, not %d", f.Format, c.name, r>>8, light)
			}
		}
	}
	for _, c := range [][2]byte{{16, 0}, {235, 255}, {0, 0}, {255, 255}, {126, 128}} {
		if b := brightness[c[0]]; b != c[1] {
			t.Errorf("brightness %d becomes %d, not %d", c[0], b, c[1])
		}
	}
	if colour[128] != 128 || colour[16] != 1 || colour[240] != 255 {
		t.Errorf("colours: %d %d %d", colour[16], colour[128], colour[240])
	}

	// Combs of an interlaced picture are gone in a photo.
	combs := scene(w, h, func(_, y int) float64 { return float64(y % 2 * 200) })
	b, err := combs.photo(true)
	if err != nil {
		t.Fatal(err)
	}
	img, _ := jpeg.Decode(bytes.NewReader(b))
	if r, _, _, _ := img.At(10, 21).RGBA(); r>>8 > 10 {
		t.Errorf("a line of the other field is %d", r>>8)
	}

	for _, f := range []Frame{
		{Format: "YUYV", Width: w, Height: h, Data: yuyv.Data[:100]},
		{Format: "RGB3", Width: w, Height: h, Data: yuyv.Data},
		{Format: "MJPG", Width: w, Height: h, Data: full[:50]},
	} {
		if _, err := f.grid(); err == nil {
			t.Errorf("a damaged frame in %s was accepted", f.Format)
		}
	}
}

func TestLevel(t *testing.T) {
	if l := (Sound{PCM: []byte{0, 0, 0, 0x80, 0xff, 0x3f, 1}}).level(); l != 1 {
		t.Errorf("%f", l)
	}
	if l := (Sound{}).level(); l != 0 {
		t.Errorf("%f", l)
	}
}
