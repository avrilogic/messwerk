// Package v4l2 opens cameras and grabbers through Linux' own interface,
// Video4Linux. It reads the frames itself instead of letting a program do
// it, so a device can be watched, recorded and adjusted at the same time.
package v4l2

import (
	"bytes"
	"cmp"
	"image"
	"image/jpeg"
	"slices"
	"strings"

	"messwerk/internal/video"
)

// names of the formats the core can read.
var names = map[string]string{
	"MJPG": "Motion JPEG (compressed)", "JPEG": "JPEG (compressed)",
	"YUYV": "YUYV 4:2:2 (uncompressed)", "UYVY": "UYVY 4:2:2 (uncompressed)",
	"NV12": "NV12 4:2:0 (uncompressed)", "YU12": "YUV 4:2:0 (uncompressed)", "GREY": "Grey (uncompressed)",
}

// span is a range of sizes a device can scale to.
type span struct{ min, max, step int }

func (s span) fit(n int) int {
	return min(max(n-(n-s.min)%max(s.step, 1), s.min), s.max)
}

func (s span) has(n int) bool { return s.fit(n) == n && n%2 == 0 }

// common are sizes people ask for by name.
var common = []video.Size{
	{Width: 3840, Height: 2160}, {Width: 2560, Height: 1440}, {Width: 1920, Height: 1080}, {Width: 1280, Height: 960}, {Width: 1280, Height: 720}, {Width: 1024, Height: 768}, {Width: 800, Height: 600},
	{Width: 720, Height: 576}, {Width: 720, Height: 480}, {Width: 640, Height: 480}, {Width: 576, Height: 384}, {Width: 480, Height: 360}, {Width: 352, Height: 288}, {Width: 320, Height: 240},
}

// choose picks some sizes from a range. A standard limits the height: PAL
// has 576 lines, NTSC 480.
func choose(w, h span, standard string) []video.Size {
	lines := h.max
	if n := linesOf(standard); n > 0 {
		lines = min(lines, n)
	}
	list := []video.Size{{Width: w.fit(w.max), Height: h.fit(lines)}}
	for _, s := range common {
		if w.has(s.Width) && h.has(s.Height) && s.Height <= lines && !slices.ContainsFunc(list, func(x video.Size) bool { return x.Width == s.Width && x.Height == s.Height }) {
			list = append(list, s)
		}
	}
	return list
}

// linesOf is the height of a picture in a TV standard, 0 without one.
func linesOf(standard string) int {
	switch {
	case standard == "":
		return 0
	case strings.HasPrefix(standard, "NTSC"), standard == "PAL-M", standard == "PAL-60":
		return 480
	}
	return 576
}

// fixed are the sizes of a device that does not say what it can: grabbers
// for TV pictures.
func fixed(standard string, now video.Size) []video.Size {
	list := []video.Size{now}
	lines := cmp.Or(linesOf(standard), now.Height)
	for _, s := range []video.Size{{Width: 720, Height: lines}, {Width: 360, Height: lines / 2}} {
		if s.Width != now.Width || s.Height != now.Height {
			list = append(list, s)
		}
	}
	return list
}

func sortSizes(list []video.Size) {
	slices.SortStableFunc(list, func(a, b video.Size) int { return b.Width*b.Height - a.Width*a.Height })
}

// label makes a driver's name fit to show: "White Balance, Automatic".
func label(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return strings.TrimSpace(strings.ToValidUTF8(string(b), ""))
}

// slug makes a name fit for an address.
func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if b.Len() > 0 && !strings.HasSuffix(b.String(), "-") {
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// tight removes what the driver adds at the end of each line. lines counts
// every line of every plane.
func tight(data []byte, stride, width, lines int) []byte {
	if stride <= width || len(data) < stride*(lines-1)+width {
		return bytes.Clone(data)
	}
	out := make([]byte, 0, width*lines)
	for i := range lines {
		out = append(out, data[i*stride:][:width]...)
	}
	return out
}

// tables is the part of a JPEG with the standard Huffman tables.
var tables = func() []byte {
	var b bytes.Buffer
	_ = jpeg.Encode(&b, image.NewYCbCr(image.Rect(0, 0, 8, 8), image.YCbCrSubsampleRatio420), nil)
	return segment(b.Bytes(), 0xC4)
}()

// segment finds a part of a JPEG's head by its marker.
func segment(b []byte, marker byte) []byte {
	for i := 2; i+4 <= len(b) && b[i] == 0xFF && b[i+1] != 0xDA; {
		n := 2 + int(b[i+2])<<8 + int(b[i+3])
		if b[i+1] == marker && i+n <= len(b) {
			return b[i : i+n]
		}
		i += n
	}
	return nil
}

// whole makes a JPEG of what a camera sends. Many leave out the Huffman
// tables, because every frame has the same.
func whole(b []byte) []byte {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return nil
	}
	if segment(b, 0xC4) != nil {
		return bytes.Clone(b)
	}
	return slices.Concat(b[:2], tables, b[2:])
}
