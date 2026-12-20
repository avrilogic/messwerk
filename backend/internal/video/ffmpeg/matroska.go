package ffmpeg

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"time"

	"messwerk/internal/video"
)

// This file writes the simplest Matroska stream ffmpeg reads: one picture
// track, one for sound, and every piece with the time it was taken. Only
// the order and the times matter; nobody ever sees this stream.
// https://www.rfc-editor.org/rfc/rfc9559

// tick is the precision of the times.
const tick = 100 * time.Microsecond

const (
	pictureTrack = 1
	soundTrack   = 2
)

// element is an id, a length and the content.
func element(id uint32, content ...[]byte) []byte {
	b := idBytes(id)
	size := 0
	for _, c := range content {
		size += len(c)
	}
	b = append(b, length(size)...)
	for _, c := range content {
		b = append(b, c...)
	}
	return b
}

func idBytes(id uint32) []byte {
	b := binary.BigEndian.AppendUint32(nil, id)
	for len(b) > 1 && b[0] == 0 {
		b = b[1:]
	}
	return b
}

// length is always written with eight bytes.
func length(n int) []byte { return binary.BigEndian.AppendUint64(nil, 1<<56|uint64(n)) }

func number(id uint32, n uint64) []byte { return element(id, binary.BigEndian.AppendUint64(nil, n)) }
func text(id uint32, s string) []byte   { return element(id, []byte(s)) }
func float(id uint32, f float64) []byte {
	return element(id, binary.BigEndian.AppendUint64(nil, math.Float64bits(f)))
}

// raw are the names ffmpeg knows uncompressed pictures by.
var raw = map[string]string{"YUYV": "YUY2", "UYVY": "UYVY", "NV12": "NV12", "YU12": "I420", "GREY": "Y800"}

// header begins the stream.
func header(set video.Setup) ([]byte, error) {
	picture := [][]byte{number(0xB0, uint64(set.Width)), number(0xBA, uint64(set.Height))}
	codec := "V_MJPEG"
	if !video.Compressed(set.Format) {
		four, ok := raw[set.Format]
		if !ok {
			return nil, fmt.Errorf("pictures in %q cannot be recorded", set.Format)
		}
		codec = "V_UNCOMPRESSED"
		picture = append(picture, text(0x2EB524, four)) // ColourSpace
	}
	track := func(n uint64, kind uint64, codec string, more ...[]byte) []byte {
		return element(0xAE, slices.Concat([][]byte{
			number(0xD7, n), number(0x73C5, n), number(0x83, kind), number(0x9C, 0), text(0x86, codec),
		}, more)...)
	}
	more := [][]byte{element(0xE0, picture...)}
	if set.Rate > 0 {
		more = append(more, number(0x23E383, uint64(1e9/set.Rate))) // DefaultDuration
	}
	tracks := [][]byte{track(pictureTrack, 1, codec, more...)}
	if set.Card != "" {
		tracks = append(tracks, track(soundTrack, 2, "A_PCM/INT/LIT", element(0xE1,
			float(0xB5, video.SoundRate), number(0x9F, video.SoundChannels), number(0x6264, 16))))
	}
	return slices.Concat(
		element(0x1A45DFA3, number(0x4286, 1), number(0x42F7, 1), number(0x42F2, 4), number(0x42F3, 8),
			text(0x4282, "matroska"), number(0x4287, 4), number(0x4285, 2)),
		idBytes(0x18538067), []byte{0x01, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}, // a segment without an end
		element(0x1549A966, number(0x2AD7B1, uint64(tick)), text(0x4D80, "messwerk"), text(0x5741, "messwerk")),
		element(0x1654AE6B, tracks...),
	), nil
}

// blockHeader begins one piece with size bytes, taken at after the start.
// The piece itself follows; it is not copied.
func blockHeader(track byte, at time.Duration, size int) []byte {
	stamp := number(0xE7, uint64(at/tick))
	block := slices.Concat([]byte{0xA3}, length(4+size), []byte{0x80 | track, 0, 0, 0x80})
	return slices.Concat(idBytes(0x1F43B675), length(len(stamp)+len(block)+size), stamp, block)
}
