// Package demo simulates two video devices for development and tests: a
// grabber with a video recorder behind it and a camera. The recorder plays
// on the first input; on the second one its tape is at its end.
package demo

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"math"
	"slices"
	"sync"
	"time"

	"messwerk/internal/video"
)

const (
	grabber = "demo-grabber"
	camera  = "demo-camera"
	card    = "Demo"
)

const (
	brightness = iota + 1
	autoGain
	gain
	flicker
	sharpen
)

// Devices implements video.Devices and video.Microphone.
type Devices struct {
	mu     sync.Mutex
	states map[string]*state // survive closing, as in a real device
}

var (
	_ video.Devices    = (*Devices)(nil)
	_ video.Microphone = (*Devices)(nil)
)

type state struct {
	mode     video.Mode
	controls []video.Control
}

// New returns the two devices.
func New() *Devices {
	controls := func() []video.Control {
		return []video.Control{
			{ID: brightness, Name: "Brightness", Kind: video.Slider, Min: -128, Max: 127, Step: 1},
			{ID: autoGain, Name: "Gain, Automatic", Kind: video.Switch, Max: 1, Step: 1, Default: 1, Value: 1},
			{ID: gain, Name: "Gain", Kind: video.Slider, Max: 255, Step: 5, Default: 100, Value: 100, Inactive: true},
			{ID: flicker, Name: "Power Line Frequency", Kind: video.Menu, Max: 2, Step: 1, Default: 1, Value: 1,
				Choices: []video.Choice{{Value: 0, Name: "Disabled"}, {Value: 1, Name: "50 Hz"}, {Value: 2, Name: "60 Hz"}}},
			{ID: sharpen, Name: "Focus Once", Kind: video.Button, Max: 1},
		}
	}
	return &Devices{states: map[string]*state{
		grabber: {mode: video.Mode{Standard: "PAL", Format: "YUYV", Width: 720, Height: 576, Rate: 25}, controls: controls()},
		camera:  {mode: video.Mode{Format: "MJPG", Width: 640, Height: 480, Rate: 30}, controls: controls()[:1]},
	}}
}

// Run implements video.Devices.
func (d *Devices) Run(ctx context.Context, plugged func(video.Plugged)) {
	plugged(video.Plugged{
		Sources: []video.Source{
			{ID: camera, Name: "Camera (simulated)", Detail: "demo"},
			{ID: grabber, Name: "Video grabber (simulated)", Detail: "demo", Card: card},
		},
		Cards: []video.Card{{ID: card, Name: "Sound of the grabber (simulated)"}},
	})
	<-ctx.Done()
}

// Open implements video.Devices.
func (d *Devices) Open(id string) (video.Device, error) {
	s := d.states[id]
	if s == nil {
		return nil, errors.New("the device was unplugged")
	}
	return &device{id: id, all: d, state: s}, nil
}

type device struct {
	id    string
	all   *Devices
	state *state // all.mu guards it
}

func (d *device) Close() error { return nil }

func (d *device) options() video.Options {
	o := video.Options{Controls: slices.Clone(d.state.controls)}
	if d.id == camera {
		rates := []float64{30, 15}
		sizes := []video.Size{{Width: 1280, Height: 720, Rates: rates}, {Width: 640, Height: 480, Rates: rates}}
		o.Inputs = []video.Input{{Index: 0, Name: "Camera 1"}}
		o.Formats = []video.Format{
			{Code: "MJPG", Name: "Motion JPEG (compressed)", Sizes: sizes},
			{Code: "YUYV", Name: "YUYV 4:2:2 (uncompressed)", Sizes: sizes[1:]},
		}
		return o
	}
	lines := 576
	if d.state.mode.Standard == "NTSC" {
		lines = 480
	}
	o.Inputs = []video.Input{{Index: 0, Name: "Composite"}, {Index: 1, Name: "S-Video"}}
	o.Standards = []string{"PAL", "NTSC"}
	o.Formats = []video.Format{{Code: "YUYV", Name: "YUYV 4:2:2 (uncompressed)", Sizes: []video.Size{{Width: 720, Height: lines}, {Width: 360, Height: lines / 2}}}}
	o.Interlaced = d.state.mode.Height == lines
	return o
}

// Apply implements video.Device.
func (d *device) Apply(m video.Mode) error {
	d.all.mu.Lock()
	defer d.all.mu.Unlock()
	now := &d.state.mode
	o := d.options()
	if m.Input >= 0 && m.Input < len(o.Inputs) {
		now.Input = m.Input
	}
	if slices.Contains(o.Standards, m.Standard) {
		now.Standard = m.Standard
		now.Rate = map[string]float64{"PAL": 25, "NTSC": 29.97}[m.Standard]
		o = d.options()
	}
	if i := slices.IndexFunc(o.Formats, func(f video.Format) bool { return f.Code == m.Format }); i >= 0 {
		now.Format = m.Format
	}
	format := o.Formats[slices.IndexFunc(o.Formats, func(f video.Format) bool { return f.Code == now.Format })]
	best := format.Sizes[0]
	for _, s := range format.Sizes {
		if abs(s.Width-m.Width)+abs(s.Height-m.Height) < abs(best.Width-m.Width)+abs(best.Height-m.Height) {
			best = s
		}
	}
	now.Width, now.Height = best.Width, best.Height
	if slices.Contains(best.Rates, m.Rate) {
		now.Rate = m.Rate
	}
	return nil
}

func abs(n int) int { return max(n, -n) }

// State implements video.Device.
func (d *device) State() (video.Mode, video.Options, error) {
	d.all.mu.Lock()
	defer d.all.mu.Unlock()
	return d.state.mode, d.options(), nil
}

// Set implements video.Device.
func (d *device) Set(control uint32, value int64) ([]video.Control, error) {
	d.all.mu.Lock()
	defer d.all.mu.Unlock()
	list := d.state.controls
	for i := range list {
		if list[i].ID != control {
			continue
		}
		if list[i].Inactive {
			return nil, errors.New("the automatic is on")
		}
		if list[i].Kind != video.Button {
			list[i].Value = value
		}
		if control == autoGain {
			list[i+1].Inactive = value == 1
		}
		return slices.Clone(list), nil
	}
	return nil, errors.New("there is no such control")
}

// Stream implements video.Device.
func (d *device) Stream(ctx context.Context, frame func(video.Frame)) error {
	d.all.mu.Lock()
	m := d.state.mode
	d.all.mu.Unlock()
	start := time.Now()
	tick := time.NewTicker(time.Duration(float64(time.Second) / m.Rate))
	defer tick.Stop()
	still := bars(m.Width, m.Height)
	for {
		var now time.Time
		select {
		case <-ctx.Done():
			return ctx.Err()
		case now = <-tick.C:
		}
		d.all.mu.Lock()
		light := int(d.state.controls[0].Value)
		d.all.mu.Unlock()
		f := video.Frame{At: now, Format: m.Format, Width: m.Width, Height: m.Height, Data: bytes.Clone(still)}
		if m.Input == 0 {
			ball(f.Data, m.Width, m.Height, now.Sub(start).Seconds())
		}
		if light != 0 {
			for i := 0; i < len(f.Data); i += 2 {
				f.Data[i] = byte(min(max(int(f.Data[i])+light, 0), 255))
			}
		}
		if m.Format == "MJPG" {
			f.Data = compress(f)
		}
		frame(f)
	}
}

// bars are the colour bars of a TV test picture, as YUYV.
func bars(w, h int) []byte {
	colours := [][3]byte{{235, 128, 128}, {210, 16, 146}, {170, 166, 16}, {145, 54, 34}, {106, 202, 222}, {81, 90, 240}, {41, 240, 110}, {16, 128, 128}}
	b := make([]byte, 0, 2*w*h)
	for y := range h {
		for x := 0; x < w; x += 2 {
			c := colours[x*len(colours)/w]
			if y > h*3/4 {
				c = [3]byte{byte(16 + x*219/w), 128, 128}
			}
			b = append(b, c[0], c[1], c[0], c[2])
		}
	}
	return b
}

// ball draws something that moves.
func ball(b []byte, w, h int, t float64) {
	r := h / 8
	cx, cy := w/2+int(float64(w/2-r)*math.Sin(t)), h/2+int(float64(h/2-r)*math.Sin(1.7*t))
	for y := max(cy-r, 0); y < min(cy+r, h); y++ {
		half := int(math.Sqrt(float64(r*r - (y-cy)*(y-cy))))
		for x := max(cx-half, 0); x < min(cx+half, w); x++ {
			i := 2 * (y*w + x)
			b[i], b[i+1] = 235, 128
		}
	}
}

func compress(f video.Frame) []byte {
	img := image.NewYCbCr(image.Rect(0, 0, f.Width, f.Height), image.YCbCrSubsampleRatio422)
	for i := range f.Width * f.Height / 2 {
		p := f.Data[4*i:]
		img.Y[2*i], img.Cb[i], img.Y[2*i+1], img.Cr[i] = p[0], p[1], p[2], p[3]
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, img, &jpeg.Options{Quality: 80}) // cannot fail
	return b.Bytes()
}

// Listen implements video.Microphone: a quiet tone with a beep every second.
func (d *Devices) Listen(ctx context.Context, _ string, sound func(video.Sound)) error {
	const long = time.Second / 50
	tick := time.NewTicker(long)
	defer tick.Stop()
	for n := 0; ; {
		var now time.Time
		select {
		case <-ctx.Done():
			return ctx.Err()
		case now = <-tick.C:
		}
		b := make([]byte, 0, video.SoundRate/50*video.SoundChannels*2)
		for range video.SoundRate / 50 {
			loud := 800.0
			if n%video.SoundRate < video.SoundRate/10 {
				loud = 8000
			}
			v := uint16(int16(loud * math.Sin(2*math.Pi*440*float64(n)/video.SoundRate)))
			b = binary.LittleEndian.AppendUint16(binary.LittleEndian.AppendUint16(b, v), v)
			n++
		}
		sound(video.Sound{At: now.Add(-long), PCM: b})
	}
}
