package v4l2

import (
	"bytes"
	"image"
	"image/jpeg"
	"testing"
)

func TestTablesAreAdded(t *testing.T) {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 16, 16)), nil); err != nil {
		t.Fatal(err)
	}
	full := b.Bytes()
	if !bytes.Equal(whole(full), full) {
		t.Error("a complete JPEG must stay as it is")
	}
	cut := bytes.Replace(full, segment(full, 0xC4), nil, 1)
	if len(cut) == len(full) {
		t.Fatal("nothing was cut")
	}
	if _, err := jpeg.Decode(bytes.NewReader(whole(cut))); err != nil {
		t.Errorf("without tables: %v", err)
	}
	if whole([]byte("no picture")) != nil {
		t.Error("what is no JPEG is nothing")
	}
}

func TestTight(t *testing.T) {
	if b := tight([]byte("ab..cd..ef"), 4, 2, 3); string(b) != "abcdef" {
		t.Errorf("%q", b)
	}
	if b := tight([]byte("abcdef"), 2, 2, 3); string(b) != "abcdef" {
		t.Errorf("%q", b)
	}
}

func TestSizes(t *testing.T) {
	w, h := span{144, 720, 1}, span{115, 576, 1}
	pal, ntsc := choose(w, h, "PAL"), choose(w, h, "NTSC-M")
	if s := pal[0]; s.Width != 720 || s.Height != 576 {
		t.Errorf("PAL begins with %v", s)
	}
	if s := ntsc[0]; s.Width != 720 || s.Height != 480 {
		t.Errorf("NTSC begins with %v", s)
	}
	for _, s := range ntsc {
		if s.Height > 480 || s.Width > 720 {
			t.Errorf("NTSC has %v", s)
		}
	}
	if s := fixed("PAL-BG", ntsc[0]); len(s) != 3 || s[1].Height != 576 {
		t.Errorf("a device that says nothing: %v", s)
	}
}

func TestSlug(t *testing.T) {
	if s := slug(" USB2.0 Grabber (v3)!"); s != "usb2-0-grabber-v3" {
		t.Errorf("%q", s)
	}
}
