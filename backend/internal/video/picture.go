package video

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
)

// Formats are what this package can read, the best for a live picture
// first. The names are those of V4L2.
var Formats = []string{"MJPG", "JPEG", "YUYV", "UYVY", "NV12", "YU12", "GREY"}

// Compressed says that a frame is a JPEG as it is.
func Compressed(format string) bool { return format == "MJPG" || format == "JPEG" }

// plane is one part of a picture: pixel x, y is pix[y*stride+x*step].
type plane struct {
	pix          []byte
	stride, step int
}

// planes splits an uncompressed frame into brightness and colour. cw and ch
// say how many pixels share a colour.
func (f Frame) planes() (y, cb, cr plane, cw, ch int, err error) {
	w, h, d := f.Width, f.Height, f.Data
	need := map[string]int{"YUYV": 2 * w * h, "UYVY": 2 * w * h, "NV12": w * h * 3 / 2, "YU12": w * h * 3 / 2, "GREY": w * h}[f.Format]
	if need == 0 || w%2 != 0 || len(d) < need {
		return y, cb, cr, 0, 0, fmt.Errorf("a frame of %d × %d in %q with %d bytes makes no picture", w, h, f.Format, len(d))
	}
	switch f.Format {
	case "YUYV":
		return plane{d, 2 * w, 2}, plane{d[1:], 2 * w, 4}, plane{d[3:], 2 * w, 4}, 2, 1, nil
	case "UYVY":
		return plane{d[1:], 2 * w, 2}, plane{d, 2 * w, 4}, plane{d[2:], 2 * w, 4}, 2, 1, nil
	case "NV12":
		return plane{d, w, 1}, plane{d[w*h:], w, 2}, plane{d[w*h+1:], w, 2}, 2, 2, nil
	case "YU12":
		return plane{d, w, 1}, plane{d[w*h:], w / 2, 1}, plane{d[w*h+w*h/4:], w / 2, 1}, 2, 2, nil
	}
	return plane{d, w, 1}, plane{}, plane{}, 0, 0, nil
}

// field is how the lines of an interlaced picture are used.
type field int

const (
	// bothFields takes every line.
	bothFields field = iota
	// oneField takes every second line: half the height, no combs.
	oneField
)

// picture turns an uncompressed frame into an image.
func (f Frame) picture(use field) (image.Image, error) {
	y, cb, cr, cw, ch, err := f.planes()
	if err != nil {
		return nil, err
	}
	every := 1
	if use == oneField {
		every = 2
	}
	bounds := image.Rect(0, 0, f.Width, f.Height/every)
	if cw == 0 {
		img := image.NewGray(bounds)
		for row := range bounds.Dy() {
			copy(img.Pix[row*img.Stride:], y.pix[row*every*y.stride:][:f.Width])
		}
		return img, nil
	}
	img := image.NewYCbCr(bounds, image.YCbCrSubsampleRatio422)
	for row := range bounds.Dy() {
		line := row * every
		take(img.Y[row*img.YStride:][:f.Width], y.pix[line*y.stride:], y.step, &brightness)
		take(img.Cb[row*img.CStride:][:f.Width/2], cb.pix[line/ch*cb.stride:], cb.step, &colour)
		take(img.Cr[row*img.CStride:][:f.Width/2], cr.pix[line/ch*cr.stride:], cr.step, &colour)
	}
	return img, nil
}

func take(to, from []byte, step int, scale *[256]byte) {
	for i := range to {
		to[i] = scale[from[i*step]]
	}
}

// Video has black at 16 and white at 235, a JPEG at 0 and 255. Without this
// a live picture is paler than its recording.
var (
	brightness = stretch(16, 219, 0)
	colour     = stretch(128, 224, 128)
)

func stretch(from, span, to int) (t [256]byte) {
	for i := range t {
		t[i] = byte(min(max(((i-from)*255+span*256+span/2)/span-256+to, 0), 255))
	}
	return t
}

// encode returns the frame as a JPEG. A frame that is one already stays as
// it is.
func (f Frame) encode(use field, quality int) ([]byte, error) {
	if Compressed(f.Format) {
		return f.Data, nil
	}
	img, err := f.picture(use)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = jpeg.Encode(&b, img, &jpeg.Options{Quality: quality})
	return b.Bytes(), err
}

// photo returns the frame as a JPEG in full height. Of an interlaced
// picture it takes one half and fills the lines between.
func (f Frame) photo(interlaced bool) ([]byte, error) {
	if Compressed(f.Format) || !interlaced {
		return f.encode(bothFields, 95)
	}
	half, err := f.picture(oneField)
	if err != nil {
		return nil, err
	}
	src, ok := half.(*image.YCbCr)
	if !ok {
		return f.encode(bothFields, 95)
	}
	full := image.NewYCbCr(image.Rect(0, 0, f.Width, f.Height/2*2), src.SubsampleRatio)
	fill := func(to, from []byte, stride int) {
		last := len(from)/stride - 1
		for row := range 2 * (last + 1) {
			a, b := from[row/2*stride:], from[min(row/2+row%2, last)*stride:]
			for x := range stride {
				to[row*stride+x] = byte((int(a[x]) + int(b[x]) + 1) / 2)
			}
		}
	}
	fill(full.Y, src.Y, src.YStride)
	fill(full.Cb, src.Cb, src.CStride)
	fill(full.Cr, src.Cr, src.CStride)
	var b bytes.Buffer
	err = jpeg.Encode(&b, full, &jpeg.Options{Quality: 95})
	return b.Bytes(), err
}

// grid measures the brightness of the fields.
func (f Frame) grid() (g grid, err error) {
	var y plane
	w, h := f.Width, f.Height
	if Compressed(f.Format) {
		img, err := jpeg.Decode(bytes.NewReader(f.Data))
		if err != nil {
			return g, err
		}
		w, h = img.Bounds().Dx(), img.Bounds().Dy()
		switch img := img.(type) {
		case *image.YCbCr:
			y = plane{img.Y, img.YStride, 1}
		case *image.Gray:
			y = plane{img.Pix, img.Stride, 1}
		default:
			return g, fmt.Errorf("a JPEG with the colours %T", color.Model(img.ColorModel()))
		}
	} else if y, _, _, _, _, err = f.planes(); err != nil {
		return g, err
	}
	if w < columns || h < rows {
		return g, fmt.Errorf("a picture of %d × %d is too small", w, h)
	}
	for row := range rows {
		for col := range columns {
			sum, n := 0, 0
			for py := row * h / rows; py < (row+1)*h/rows; py++ {
				line := y.pix[py*y.stride:]
				for px := col * w / columns; px < (col+1)*w/columns; px++ {
					sum += int(line[px*y.step])
					n++
				}
			}
			g[row*columns+col] = float64(sum) / float64(n)
		}
	}
	return g, nil
}
