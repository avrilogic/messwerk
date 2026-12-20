package ffmpeg

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"messwerk/internal/platform/testtool"
	"messwerk/internal/video"
)

var start = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

const flashAt, flashFor, clipFor = 2 * time.Second, 200 * time.Millisecond, 4 * time.Second

// gray is a YUYV frame of one brightness.
func gray(w, h int, y byte) []byte {
	b := bytes.Repeat([]byte{y, 128}, w*h)
	return b
}

// clip records four seconds with a flash and a beep at the same moment,
// and returns the file.
func clip(t *testing.T, program string, set video.Setup) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "a.mp4")
	p, err := FFmpeg{Program: program}.Start(video.Take{File: file, Setup: set, Start: start})
	if err != nil {
		t.Fatal(err)
	}
	dark, bright := gray(set.Width, set.Height, 16), gray(set.Width, set.Height, 235)
	inFlash := func(at time.Duration) bool { return at >= flashAt && at < flashAt+flashFor }
	p.Frame(video.Frame{At: start.Add(-time.Second), Data: bright}) // from before: left out
	sample := 0
	for at := time.Duration(0); at < clipFor; at += 20 * time.Millisecond {
		// 25 frames a second that do not come like clockwork, and a grabber
		// that loses its way for a moment.
		if at%(40*time.Millisecond) == 0 && (at < time.Second || at > 1300*time.Millisecond) {
			data := dark
			if inFlash(at) {
				data = bright
			}
			p.Frame(video.Frame{At: start.Add(at + at%(120*time.Millisecond)/20), Data: data})
		}
		pcm := make([]byte, piece)
		for i := 0; i < len(pcm); i += 4 {
			v := 0.0
			if inFlash(at) {
				v = 12000 * math.Sin(2*math.Pi*1000*float64(sample)/video.SoundRate)
			}
			sample++
			binary.LittleEndian.PutUint16(pcm[i:], uint16(int16(v)))
			binary.LittleEndian.PutUint16(pcm[i+2:], uint16(int16(v)))
		}
		p.Sound(video.Sound{At: start.Add(at), PCM: pcm})
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	p.Frame(video.Frame{At: start.Add(time.Hour), Data: dark}) // too late, and harmless
	select {
	case <-p.Failed():
		t.Error("it did not fail")
	default:
	}
	if p.Lost() != 0 {
		t.Errorf("%d frames lost", p.Lost())
	}
	return file
}

func TestPictureAndSoundStayTogether(t *testing.T) {
	program := testtool.FFmpeg(t)
	file := clip(t, program, video.Setup{
		Mode:  video.Mode{Format: "YUYV", Width: 360, Height: 288, Rate: 25},
		Shape: "4:3", Interlaced: true, Card: "x",
	})

	var said bytes.Buffer
	cmd := exec.Command(program, "-hide_banner", "-i", file, "-map", "0:v", "-vf", "showinfo", "-f", "null", "-")
	cmd.Stderr = &said
	if err := cmd.Run(); err != nil {
		t.Fatalf("%v\n%s", err, &said)
	}
	out := said.String()
	if !strings.Contains(out, "DAR 4:3") || !strings.Contains(out, "h264") || !strings.Contains(out, "aac") {
		t.Errorf("not the file we want:\n%s", out)
	}
	frames := regexp.MustCompile(`pts_time:([\d.]+).* mean:\[(\d+)`).FindAllStringSubmatch(out, -1)
	// Two full pictures from each of the 92 interlaced ones.
	if len(frames) < 170 || len(frames) > 190 {
		t.Errorf("%d pictures", len(frames))
	}
	seen := -1.0
	for _, f := range frames {
		// The filter mixes the first bright picture with the dark one before.
		if y, _ := strconv.Atoi(f[2]); y > 60 && seen < 0 {
			seen, _ = strconv.ParseFloat(f[1], 64)
		}
	}
	if math.Abs(seen-flashAt.Seconds()) > 0.045 {
		t.Errorf("the flash is at %.3f s", seen)
	}
	if last, _ := strconv.ParseFloat(frames[len(frames)-1][1], 64); math.Abs(last-clipFor.Seconds()) > 0.1 {
		t.Errorf("the last picture is at %.3f s", last)
	}

	pcm, err := exec.Command(program, "-v", "error", "-i", file, "-map", "0:a", "-f", "s16le", "-ac", "1", "-ar", "48000", "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	heard := -1.0
	for i := 0; i+1 < len(pcm) && heard < 0; i += 2 {
		if v := int16(binary.LittleEndian.Uint16(pcm[i:])); v > 6000 {
			heard = float64(i/2) / 48000
		}
	}
	if math.Abs(heard-flashAt.Seconds()) > 0.03 {
		t.Errorf("the beep is at %.3f s", heard)
	}
}

func TestSquarePixelsWithoutSound(t *testing.T) {
	program := testtool.FFmpeg(t)
	file := clip(t, program, video.Setup{Mode: video.Mode{Format: "YUYV", Width: 322, Height: 242}})
	out, _ := exec.Command(program, "-hide_banner", "-i", file).CombinedOutput()
	if s := string(out); !strings.Contains(s, "322x242") || strings.Contains(s, "Audio") || strings.Contains(s, "DAR 4:3") {
		t.Errorf("not the file we want:\n%s", s)
	}
}

func TestFailures(t *testing.T) {
	set := video.Setup{Mode: video.Mode{Format: "YUYV", Width: 320, Height: 240}}
	take := video.Take{File: filepath.Join(t.TempDir(), "a.mp4"), Setup: set, Start: start}
	if _, err := (FFmpeg{Program: "no-such-ffmpeg"}).Start(take); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Errorf("without ffmpeg: %v", err)
	}
	program := testtool.FFmpeg(t)
	other := take
	other.Setup.Format = "H264"
	if _, err := (FFmpeg{Program: program}).Start(other); err == nil {
		t.Error("a format we cannot hand over")
	}
	// A folder that is not there: ffmpeg gives up, and the tape says so.
	take.File = filepath.Join(filepath.Dir(take.File), "missing", "a.mp4")
	p, err := (FFmpeg{Program: program}).Start(take)
	if err != nil {
		t.Fatal(err)
	}
	for i, failed := 0, false; !failed; i++ {
		p.Frame(video.Frame{At: start.Add(time.Duration(i) * 40 * time.Millisecond), Data: gray(320, 240, 16)})
		select {
		case <-p.Failed():
			failed = true
		case <-time.After(10 * time.Millisecond):
			if i > 1000 {
				t.Fatal("it did not notice")
			}
		}
	}
	p.Frame(video.Frame{At: start, Data: gray(320, 240, 16)})
	if err := p.Close(); err == nil || !strings.Contains(err.Error(), "ffmpeg:") {
		t.Errorf("close: %v", err)
	}
	if _, err := os.Stat(take.File); err == nil {
		t.Error("there is a file")
	}
}

func TestListen(t *testing.T) {
	program := testtool.FFmpeg(t)
	ctx, cancel := context.WithCancel(t.Context())
	got := 0
	err := listen(ctx, program, []string{"-f", "lavfi", "-i", "sine=1000:r=44100"}, func(s video.Sound) {
		if len(s.PCM) != piece {
			t.Errorf("%d bytes", len(s.PCM))
		}
		if got++; got == 10 {
			cancel()
		}
	})
	if got < 10 || err == nil {
		t.Errorf("%d pieces, %v", got, err)
	}
	err = listen(t.Context(), program, []string{"-f", "lavfi", "-i", "nonsense"}, func(video.Sound) {})
	if err == nil || !strings.Contains(err.Error(), "ffmpeg:") {
		t.Errorf("a card that fails: %v", err)
	}
	if err := (FFmpeg{Program: program}).Listen(t.Context(), "0 -f evil", nil); err == nil {
		t.Error("a name that is none")
	}
}
