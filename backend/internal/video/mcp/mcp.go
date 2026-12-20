// Package mcp gives the cameras and grabbers to agents.
package mcp

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"messwerk/internal/kernel"
	"messwerk/internal/platform/mcpx"
	"messwerk/internal/video"
)

type tools struct{ *video.Service }

// Register adds the tools of the video devices.
func Register(s *mcpx.Server, v *video.Service) {
	t := tools{v}
	mcpx.Read(s, "video_devices", "List the cameras, microscopes and video grabbers that are plugged in. With device you also get its settings, "+
		"everything it could be set to, and the state of its recording.", t.devices)
	mcpx.Read(s, "video_photo", "Look through a camera, microscope or grabber: returns the present picture.", t.photo)
	mcpx.Operate(s, "video_set", "Change how a video device is used; what you leave out stays, and it is remembered for this device. "+
		"video_devices says what it can do. Not while it records, except controls and the rule for stopping.", t.set)
	mcpx.Operate(s, "video_record", "Start or stop a recording (MP4). It goes on by itself until somebody stops it or the rule for stopping applies.", t.record)
	mcpx.Read(s, "video_recordings", "List the newest video recordings. Each file can be fetched with GET from its path on this server.", t.recordings)
}

// open finds the device, the only one if none is named, and keeps it open
// until the returned function is called. It waits for a picture if that is
// wanted, and for the device's options otherwise.
func (t tools) open(ctx context.Context, device string, picture bool) (*video.CameraView, func(), error) {
	v := t.View("")
	if device == "" {
		switch len(v.Devices) {
		case 0:
			return nil, nil, kernel.Fail(kernel.Precondition, "no video device is plugged in")
		case 1:
			device = v.Devices[0].ID
		default:
			var names []string
			for _, d := range v.Devices {
				names = append(names, d.ID)
			}
			return nil, nil, kernel.Fail(kernel.Invalid, "there are several video devices, so name one: %s", strings.Join(names, ", "))
		}
	}
	changed, end := t.Watch()
	defer end()
	hide, err := t.Show(device)
	if err != nil {
		return nil, nil, err
	}
	late := time.After(10 * time.Second)
	for {
		c := t.View(device).Camera
		if c.Live || !picture && c.Open {
			return c, hide, nil
		}
		select {
		case <-changed:
			continue
		case <-ctx.Done():
			err = ctx.Err()
		case <-late:
			err = kernel.Fail(kernel.Precondition, "%s", cmp.Or(c.Problem, "the device does not answer"))
		}
		hide()
		return nil, nil, err
	}
}

type deviceIn struct {
	Device string `json:"device,omitempty" jsonschema:"id from video_devices"`
}

type control struct {
	Name    string           `json:"name"`
	Value   int64            `json:"value"`
	Default int64            `json:"default"`
	Min     int64            `json:"min"`
	Max     int64            `json:"max"`
	Choices map[string]int64 `json:"choices,omitempty"`
	// Off: another control, an automatic for example, locks it.
	Off bool `json:"locked,omitempty"`
}

type setup struct {
	Input      string  `json:"input"`
	Standard   string  `json:"standard,omitempty"`
	Format     string  `json:"format"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	Rate       float64 `json:"pictures_per_s"`
	Shape      string  `json:"shape,omitempty"`
	Interlaced bool    `json:"interlaced"`
	Sound      string  `json:"sound_card,omitempty"`
}

type rule struct {
	Still   float64       `json:"still_s,omitempty"`
	Changes video.Changes `json:"changes"`
	Longest float64       `json:"longest_s,omitempty"`
}

type state struct {
	Device    string     `json:"device"`
	Live      bool       `json:"live"`
	Problem   string     `json:"problem,omitempty"`
	Setup     setup      `json:"settings"`
	Stop      rule       `json:"stop_rule"`
	Still     float64    `json:"picture_still_for_s"`
	Recording *recording `json:"recording,omitempty"`
	Inputs    []string   `json:"inputs,omitempty"`
	Standards []string   `json:"standards,omitempty"`
	Formats   []format   `json:"formats,omitempty"`
	Controls  []control  `json:"controls,omitempty"`
}

type format struct {
	Code string `json:"code"`
	Name string `json:"name"`
	// Sizes are such as "720x576 at 25, 50".
	Sizes []string `json:"sizes"`
}

func toState(c *video.CameraView) state {
	s := c.Setup
	o := state{
		Device: c.ID, Live: c.Live, Problem: cmp.Or(c.Problem, c.SoundProblem), Still: float64(c.Still.Milliseconds()) / 1000,
		Setup: setup{Standard: s.Standard, Format: s.Format, Width: s.Width, Height: s.Height, Rate: s.Rate, Shape: s.Shape, Interlaced: s.Interlaced, Sound: s.Card},
		Stop:  rule{c.Rule.Still.Seconds(), c.Rule.Changes, c.Rule.Longest.Seconds()}, Standards: c.Options.Standards,
	}
	for _, i := range c.Options.Inputs {
		o.Inputs = append(o.Inputs, i.Name)
		if i.Index == s.Input {
			o.Setup.Input = i.Name
		}
	}
	for _, f := range c.Options.Formats {
		x := format{Code: f.Code, Name: f.Name}
		for _, s := range f.Sizes {
			size := fmt.Sprintf("%dx%d", s.Width, s.Height)
			for i, r := range s.Rates {
				size += [...]string{" at ", ", "}[min(i, 1)] + strconv.FormatFloat(r, 'g', 4, 64)
			}
			x.Sizes = append(x.Sizes, size)
		}
		o.Formats = append(o.Formats, x)
	}
	for _, k := range c.Options.Controls {
		x := control{Name: k.Name, Value: k.Value, Default: k.Default, Min: k.Min, Max: k.Max, Off: k.Inactive}
		for _, choice := range k.Choices {
			if x.Choices == nil {
				x.Choices = map[string]int64{}
			}
			x.Choices[choice.Name] = choice.Value
		}
		o.Controls = append(o.Controls, x)
	}
	if c.Running != nil {
		o.Recording = new(toRecording(c.Running.Summary))
	}
	return o
}

func (t tools) devices(ctx context.Context, in deviceIn) (any, error) {
	type device struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Recording bool   `json:"recording"`
	}
	v := t.View("")
	list := []device{}
	for _, d := range v.Devices {
		list = append(list, device{d.ID, d.Name, !d.Since.IsZero()})
	}
	cards := map[string]string{}
	for _, c := range v.Cards {
		cards[c.ID] = c.Name
	}
	o := map[string]any{"devices": list, "sound_cards": cards, "free_bytes": v.Free}
	if in.Device != "" {
		c, hide, err := t.open(ctx, in.Device, false)
		if err != nil {
			return nil, err
		}
		defer hide()
		o["device"] = toState(c)
	}
	return o, nil
}

type photoIn struct {
	deviceIn
	Width int `json:"width,omitempty" jsonschema:"at most so many pixels wide, 64 to 4096; 1024 if left out"`
}

func (t tools) photo(ctx context.Context, in photoIn) (any, error) {
	most := cmp.Or(in.Width, 1024)
	if most < 64 || most > 4096 {
		return nil, kernel.Fail(kernel.Invalid, "width goes from 64 to 4096")
	}
	c, hide, err := t.open(ctx, in.Device, true)
	if err != nil {
		return nil, err
	}
	defer hide()
	b, err := t.Photo(c.ID)
	if err != nil {
		return nil, err
	}
	img, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, kernel.Fail(kernel.Precondition, "the picture is damaged; try again")
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	tall := map[string]float64{"4:3": 3.0 / 4, "16:9": 9.0 / 16}[c.Setup.Shape]
	if tall == 0 {
		tall = float64(h) / float64(w)
	}
	// Only ever smaller, also where the pixels are not square.
	to := min(w, most, int(float64(h)/tall+0.5))
	if high := int(float64(to)*tall + 0.5); to != w || high != h {
		var out bytes.Buffer
		if err := jpeg.Encode(&out, shrink(img, to, high), &jpeg.Options{Quality: 90}); err != nil {
			return nil, err
		}
		b, w, h = out.Bytes(), to, high
	}
	return mcpx.WithPicture{Data: map[string]any{"device": c.ID, "width": w, "height": h}, Type: "image/jpeg", Bytes: b}, nil
}

// shrink averages the pixels that become one.
func shrink(img image.Image, w, h int) image.Image {
	from := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		y0, y1 := y*from.Dy()/h, max((y+1)*from.Dy()/h, y*from.Dy()/h+1)
		for x := range w {
			x0, x1 := x*from.Dx()/w, max((x+1)*from.Dx()/w, x*from.Dx()/w+1)
			var r, g, b, n uint32
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, _ := img.At(from.Min.X+sx, from.Min.Y+sy).RGBA()
					r, g, b, n = r+cr>>8, g+cg>>8, b+cb>>8, n+1
				}
			}
			i := out.PixOffset(x, y)
			out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = byte(r/n), byte(g/n), byte(b/n), 255
		}
	}
	return out
}

type setIn struct {
	deviceIn
	Input      *string  `json:"input,omitempty" jsonschema:"name of the input"`
	Standard   *string  `json:"standard,omitempty" jsonschema:"TV standard, e.g. PAL"`
	Format     *string  `json:"format,omitempty" jsonschema:"code of the format"`
	Width      *int     `json:"width,omitempty"`
	Height     *int     `json:"height,omitempty"`
	Rate       *float64 `json:"pictures_per_s,omitempty"`
	Shape      *string  `json:"shape,omitempty" jsonschema:"4:3, 16:9 or empty for square pixels"`
	Interlaced *bool    `json:"interlaced,omitempty" jsonschema:"true for TV signals and video tapes"`
	Sound      *string  `json:"sound_card,omitempty" jsonschema:"id of a sound card, empty for no sound"`
	Controls   []struct {
		Name  string `json:"name"`
		Value int64  `json:"value"`
	} `json:"controls,omitempty" jsonschema:"brightness and the like, by name"`
	Stop *struct {
		Still   *float64 `json:"still_s,omitempty" jsonschema:"stop when the picture has not changed for so long, 5 to 3600; 0 for never"`
		Changes *string  `json:"changes,omitempty" jsonschema:"what counts as a change: small, normal or large"`
		Longest *float64 `json:"longest_s,omitempty" jsonschema:"stop after so long, 60 to 86400; 0 for never"`
	} `json:"stop_rule,omitempty" jsonschema:"when recordings end by themselves"`
}

func put[T any](to *T, from *T) {
	if from != nil {
		*to = *from
	}
}

func (t tools) set(ctx context.Context, in setIn) (any, error) {
	c, hide, err := t.open(ctx, in.Device, false)
	if err != nil {
		return nil, err
	}
	defer hide()
	s := c.Setup
	if in.Input != nil {
		i := slices.IndexFunc(c.Options.Inputs, func(x video.Input) bool { return strings.EqualFold(x.Name, *in.Input) })
		if i < 0 {
			return nil, kernel.Fail(kernel.Invalid, "the device has no input %q", *in.Input)
		}
		s.Input = c.Options.Inputs[i].Index
	}
	put(&s.Standard, in.Standard)
	put(&s.Format, in.Format)
	put(&s.Width, in.Width)
	put(&s.Height, in.Height)
	put(&s.Rate, in.Rate)
	put(&s.Shape, in.Shape)
	put(&s.Interlaced, in.Interlaced)
	put(&s.Card, in.Sound)
	if s != c.Setup {
		if err := t.Configure(c.ID, s); err != nil {
			return nil, err
		}
		// The device opens again if it has to; then its values are the true ones.
		if c, err = t.settled(ctx, c.ID); err != nil {
			return nil, err
		}
	}
	for _, k := range in.Controls {
		i := slices.IndexFunc(c.Options.Controls, func(x video.Control) bool { return strings.EqualFold(x.Name, k.Name) })
		if i < 0 {
			return nil, kernel.Fail(kernel.Invalid, "the device has no control %q", k.Name)
		}
		if err := t.SetControl(c.ID, c.Options.Controls[i].ID, k.Value); err != nil {
			return nil, err
		}
	}
	if in.Stop != nil {
		r := c.Rule
		seconds := func(s float64) time.Duration { return time.Duration(min(max(s, -1), 1e6) * float64(time.Second)) }
		if in.Stop.Still != nil {
			r.Still = seconds(*in.Stop.Still)
		}
		if in.Stop.Longest != nil {
			r.Longest = seconds(*in.Stop.Longest)
		}
		if in.Stop.Changes != nil {
			r.Changes = video.Changes(*in.Stop.Changes)
		}
		if err := t.SetRule(c.ID, r); err != nil {
			return nil, err
		}
	}
	return toState(t.View(c.ID).Camera), nil
}

// settled waits until a device plays again after a change, or says why not.
func (t tools) settled(ctx context.Context, device string) (*video.CameraView, error) {
	changed, end := t.Watch()
	defer end()
	late := time.After(6 * time.Second)
	for {
		if c := t.View(device).Camera; c.Live {
			return c, nil
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-late:
			return t.View(device).Camera, nil // without a signal, but set
		}
	}
}

type recording struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Device  string       `json:"device"`
	State   video.State  `json:"state"`
	Ended   video.Reason `json:"ended_because,omitempty"`
	Started time.Time    `json:"started"`
	Seconds float64      `json:"seconds,omitempty"`
	Bytes   int64        `json:"bytes"`
	Path    string       `json:"path"`
}

func toRecording(s video.Summary) recording {
	r := recording{
		ID: s.ID.String(), Name: s.Name, Device: s.Source, State: s.State, Ended: s.Reason, Started: s.StartedAt, Bytes: s.Size,
		Path: "/media/video/" + s.ID.String(),
	}
	if !s.EndedAt.IsZero() {
		r.Seconds = s.EndedAt.Sub(s.StartedAt).Round(time.Second / 10).Seconds()
	}
	return r
}

type recordIn struct {
	deviceIn
	Action string `json:"action" jsonschema:"start or stop"`
	Name   string `json:"name,omitempty" jsonschema:"what the new recording is called"`
}

func (t tools) record(ctx context.Context, in recordIn) (any, error) {
	if in.Action != "start" && in.Action != "stop" {
		return nil, kernel.Fail(kernel.Invalid, "action is start or stop")
	}
	c, hide, err := t.open(ctx, in.Device, in.Action == "start")
	if err != nil {
		return nil, err
	}
	defer hide()
	var id uuid.UUID
	if in.Action == "start" {
		r, err := t.Start(c.ID, in.Name)
		if err != nil {
			return nil, err
		}
		id = r.Data().ID
	} else {
		if c.Running == nil {
			return nil, kernel.Fail(kernel.Precondition, "this device is not being recorded")
		}
		id = c.Running.ID
		if _, err := t.Stop(id); err != nil {
			return nil, err
		}
	}
	s, err := t.Get(id)
	return toRecording(s), err
}

func (t tools) recordings(context.Context, struct{}) (any, error) {
	rows, _, err := t.List(uuid.Nil(), 0)
	list := []recording{}
	for _, r := range rows {
		list = append(list, toRecording(r))
	}
	return map[string]any{"recordings": list}, err
}
