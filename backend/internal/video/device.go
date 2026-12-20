// Package video shows and records what cameras and grabbers see. This is the
// core: which device does what, when a picture counts as still, when a
// recording ends. Linux' video interface, ffmpeg, files, HTTP and protobuf
// live in the packages below it.
package video

import (
	"slices"
	"time"

	"messwerk/internal/kernel"
)

// Source is a device that is plugged in.
type Source struct {
	// ID comes from the device itself, so it is the same wherever it is
	// plugged in. Its settings are kept under it.
	ID   string
	Name string
	// Detail is for people who look for a fault, e.g. the driver.
	Detail string
	// Card is the sound card in the same device; empty if there is none.
	Card string
}

// Card is a sound card that can record.
type Card struct{ ID, Name string }

// Input is a socket of the device.
type Input struct {
	Index int
	Name  string
}

// Size of a picture with the rates it comes in, in pictures a second.
// Without rates the device decides.
type Size struct {
	Width, Height int
	Rates         []float64
}

// Format is how the device delivers a picture.
type Format struct {
	// Code is the four letters of V4L2, e.g. "YUYV".
	Code  string
	Name  string
	Sizes []Size
}

// ControlKind says how a control is operated.
type ControlKind int

const (
	Slider ControlKind = iota + 1
	Switch
	Menu
	Button
)

// Control is something the driver lets us adjust, e.g. brightness.
type Control struct {
	ID             uint32
	Name           string
	Kind           ControlKind
	Min, Max, Step int64
	Default, Value int64
	Choices        []Choice // of a Menu
	Inactive       bool     // has no effect at present, e.g. while an automatic is on
}

// Choice is an entry of a menu.
type Choice struct {
	Value int64
	Name  string
}

// Options is everything a device can do in its present mode.
type Options struct {
	Inputs    []Input
	Standards []string
	Formats   []Format
	Controls  []Control
	// Interlaced: the device sends two half pictures in one.
	Interlaced bool
}

// Mode is what a device is set to.
type Mode struct {
	Input         int
	Standard      string // empty if the input has none
	Format        string
	Width, Height int
	Rate          float64
}

// Shapes of a picture whose pixels are not square.
var Shapes = []string{"4:3", "16:9"}

// Setup is how a device is used.
type Setup struct {
	Mode
	// Shape is one of Shapes; empty for square pixels.
	Shape string
	// Interlaced makes full pictures of the two halves.
	Interlaced bool
	// Card is the sound card; empty for no sound.
	Card string
}

func (s Setup) check() error {
	if s.Width < 1 || s.Height < 1 || s.Width > 8192 || s.Height > 8192 || s.Rate < 0 || s.Rate > 1000 {
		return kernel.Fail(kernel.Invalid, "a picture of %d × %d with %g a second is not possible", s.Width, s.Height, s.Rate)
	}
	if s.Shape != "" && !slices.Contains(Shapes, s.Shape) {
		return kernel.Fail(kernel.Invalid, "the shape must be 4:3, 16:9 or empty")
	}
	return nil
}

// first is the setup of a device nobody has set up yet.
func first(src Source, m Mode, o Options) Setup {
	s := Setup{Mode: m, Interlaced: o.Interlaced, Card: src.Card}
	if m.Standard != "" {
		s.Shape = "4:3" // a TV picture
	}
	return s
}

// Config is what is remembered of a device.
type Config struct {
	// Setup is nil until somebody changes it.
	Setup    *Setup
	Controls map[uint32]int64
	Rule     *Rule
}

// Frame is one picture as the device delivers it. Nobody changes Data any
// more, so everybody may keep it.
type Frame struct {
	At            time.Time
	Format        string
	Width, Height int
	Data          []byte
}

// The format of every piece of sound: 16 bit, little endian.
const (
	SoundRate     = 48000
	SoundChannels = 2
)

// Sound is a piece of sound that began at At.
type Sound struct {
	At  time.Time
	PCM []byte
}

// level is the loudest sample, 0 to 1.
func (s Sound) level() float64 {
	top := 0
	for i := 0; i+1 < len(s.PCM); i += 2 {
		v := int(int16(uint16(s.PCM[i]) | uint16(s.PCM[i+1])<<8))
		top = max(top, v, -v)
	}
	return float64(top) / 32768
}
