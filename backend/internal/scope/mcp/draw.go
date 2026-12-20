package mcp

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"

	"messwerk/internal/scope"
)

const (
	field  = 80 // pixels
	width  = scope.Columns * field
	height = scope.Rows * field
)

var (
	ground = color.RGBA{0x10, 0x14, 0x18, 255}
	grid   = color.RGBA{0x2b, 0x33, 0x3b, 255}
	axis   = color.RGBA{0x55, 0x60, 0x6b, 255}
	marks  = color.RGBA{0xff, 0xff, 0xff, 255}
	lines  = [scope.Channels]color.RGBA{{0xf2, 0xc0, 0x37, 255}, {0x3c, 0xc8, 0xe8, 255}}
)

// draw makes the picture an agent sees.
func draw(s scope.Settings, f *scope.Frame) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	fill := func(x0, y0, x1, y1 int, c color.RGBA) {
		for y := max(y0, 0); y < min(y1, height); y++ {
			for x := max(x0, 0); x < min(x1, width); x++ {
				img.SetRGBA(x, y, c)
			}
		}
	}
	fill(0, 0, width, height, ground)
	for i := 1; i < scope.Columns; i++ {
		fill(i*field, 0, i*field+1, height, grid)
	}
	for i := 1; i < scope.Rows; i++ {
		fill(0, i*field, width, i*field+1, grid)
	}
	fill(width/2, 0, width/2+1, height, axis)
	fill(0, height/2, width, height/2+1, axis)

	span := scope.Columns * s.TimePerDiv.Seconds()
	left := -s.Trigger.Position * span
	if f.Rolling {
		left = -span
	}
	toX := func(t float64) float64 { return (t - left) / span * width }
	toY := func(ch int, v float64) float64 {
		c := s.Channels[ch]
		return height/2 - (c.Position+v/(c.VoltsPerDiv*float64(c.Probe)))*field
	}
	for _, t := range f.Traces {
		zero := int(toY(t.Channel, 0))
		fill(0, zero-2, 12, zero+3, lines[t.Channel])
		last := math.NaN()
		for i := range t.Low {
			a := float64(t.Low[i])*t.Scale + t.Offset
			b := a
			if t.High != nil {
				b = float64(t.High[i])*t.Scale + t.Offset
			}
			x := toX(f.Start + float64(i)*f.Step)
			y0, y1 := toY(t.Channel, max(a, b)), toY(t.Channel, min(a, b))
			// Join it with the point before.
			if y := last; !math.IsNaN(y) {
				y0, y1 = min(y0, y), max(y1, y)
			}
			last = toY(t.Channel, (a+b)/2)
			next := max(x+2, toX(f.Start+float64(i+1)*f.Step))
			if len(t.Low) < width { // few points: steps as wide as the samples
				fill(int(x), int(last)-1, int(next), int(last)+1, lines[t.Channel])
				next = x + 2
			}
			fill(int(x), int(y0)-1, int(next), int(y1)+1, lines[t.Channel])
		}
	}
	if !f.Rolling {
		x, y := int(toX(0)), int(toY(s.Trigger.Source, s.Trigger.Level))
		fill(x-1, 0, x+2, 14, marks)
		fill(width-14, y-1, width, y+2, marks)
	}
	var b bytes.Buffer
	err := png.Encode(&b, img)
	return b.Bytes(), err
}
