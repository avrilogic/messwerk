// Package ffmpeg writes videos and records sound with the program ffmpeg.
package ffmpeg

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"messwerk/internal/video"
)

const (
	// maxWaiting is how many bytes may wait for the encoder: some seconds of
	// uncompressed TV.
	maxWaiting = 64 << 20
	// piece is 20 ms of sound.
	piece = video.SoundRate / 50 * video.SoundChannels * 2
)

// FFmpeg implements video.Recorder and video.Microphone.
type FFmpeg struct {
	// Program is the name or path of ffmpeg.
	Program string
}

var (
	_ video.Recorder   = FFmpeg{}
	_ video.Microphone = FFmpeg{}
)

func (f FFmpeg) find() (string, error) {
	path, err := exec.LookPath(f.Program)
	if err != nil {
		return "", fmt.Errorf("%s is not installed; it is needed for recordings and for sound", f.Program)
	}
	return path, nil
}

// message keeps the end of what ffmpeg says about an error.
type message struct {
	mu  sync.Mutex
	end []byte
}

func (m *message) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.end = append(m.end, p...)
	m.end = m.end[max(0, len(m.end)-2000):]
	return len(p), nil
}

// explain adds ffmpeg's last line to err.
func (m *message) explain(err error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	lines := strings.Split(strings.TrimSpace(string(m.end)), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return fmt.Errorf("ffmpeg: %s", last)
	}
	return fmt.Errorf("ffmpeg: %w", err)
}

// arguments turn the stream of matroska.go into an MP4 file.
func arguments(t video.Take) []string {
	var filters []string
	if t.Setup.Interlaced {
		filters = append(filters, "bwdif=mode=send_field")
	}
	if t.Setup.Shape != "" {
		filters = append(filters, "setdar="+strings.Replace(t.Setup.Shape, ":", "/", 1))
	}
	// yuv420p is what every player understands; it needs even sides.
	filters = append(filters, "crop=trunc(iw/2)*2:trunc(ih/2)*2", "format=yuv420p")
	a := []string{
		"-hide_banner", "-loglevel", "error", "-f", "matroska", "-i", "pipe:0",
		"-map", "0:v:0", "-vf", strings.Join(filters, ","),
		// No B-frames: in a file written in fragments they would move the picture
		// 40 ms against the sound.
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "20", "-g", "100", "-bf", "0",
		// The times of the frames stay as they are; nothing is doubled or dropped.
		"-fps_mode", "vfr", "-enc_time_base:v", "1:90000", "-video_track_timescale", "90000",
	}
	if t.Setup.Card != "" {
		a = append(a, "-map", "0:a:0",
			// The clock of the sound card is not ours: up to 48 samples a second
			// are added or taken away, which nobody hears, and a gap stays a gap.
			"-af", "aresample=async=48:min_hard_comp=0.1:first_pts=0", "-c:a", "aac", "-b:a", "160k")
	}
	return append(a, "-movflags", "+hybrid_fragmented", "-f", "mp4", "-y", t.File)
}

// Start implements video.Recorder.
func (f FFmpeg) Start(t video.Take) (video.Tape, error) {
	program, err := f.find()
	if err != nil {
		return nil, err
	}
	head, err := header(t.Setup)
	if err != nil {
		return nil, err
	}
	said := &message{}
	cmd := exec.Command(program, arguments(t)...)
	cmd.Stderr = said
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start ffmpeg: %w", err)
	}
	p := &tape{start: t.Start, sound: t.Setup.Card != "", failed: make(chan struct{}), done: make(chan struct{})}
	p.wake = sync.NewCond(&p.mu)
	p.waiting = [][]byte{head}
	go p.write(cmd, in, said)
	return p, nil
}

// tape implements video.Tape.
type tape struct {
	start  time.Time
	sound  bool
	failed chan struct{}
	done   chan struct{}
	err    error // set before done is closed

	mu      sync.Mutex
	wake    *sync.Cond
	waiting [][]byte
	bytes   int
	lost    int
	closed  bool
}

// write feeds ffmpeg until the tape is closed and waits for the file.
func (p *tape) write(cmd *exec.Cmd, in io.WriteCloser, said *message) {
	defer close(p.done)
	var broken error
	for broken == nil {
		p.mu.Lock()
		for len(p.waiting) == 0 && !p.closed {
			p.wake.Wait()
		}
		list := p.waiting
		p.waiting, p.bytes = nil, 0
		p.mu.Unlock()
		if len(list) == 0 {
			break
		}
		for _, b := range list {
			if _, broken = in.Write(b); broken != nil {
				break
			}
		}
	}
	err := errors.Join(broken, in.Close())
	if e := cmd.Wait(); e != nil {
		err = e
	}
	if err != nil {
		p.err = said.explain(err)
		close(p.failed)
		p.mu.Lock()
		p.closed, p.waiting = true, nil
		p.mu.Unlock()
	}
}

// add queues a piece and reports whether there was room.
func (p *tape) add(track byte, at time.Time, data []byte) bool {
	since := at.Sub(p.start)
	if since < 0 {
		return true // from before the beginning
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return true
	}
	if p.bytes+len(data) > maxWaiting {
		return false
	}
	p.bytes += len(data)
	p.waiting = append(p.waiting, blockHeader(track, since, len(data)), data)
	p.wake.Signal()
	return true
}

// Frame implements video.Tape.
func (p *tape) Frame(f video.Frame) {
	if !p.add(pictureTrack, f.At, f.Data) {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.lost++
	}
}

// Sound implements video.Tape.
func (p *tape) Sound(s video.Sound) {
	if p.sound {
		p.add(soundTrack, s.At, s.PCM)
	}
}

// Lost implements video.Tape.
func (p *tape) Lost() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.lost
}

// Failed implements video.Tape.
func (p *tape) Failed() <-chan struct{} { return p.failed }

// Close implements video.Tape.
func (p *tape) Close() error {
	p.mu.Lock()
	p.closed = true
	p.wake.Signal()
	p.mu.Unlock()
	<-p.done
	return p.err
}

// cardName is what ALSA allows as the id of a card.
var cardName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Listen implements video.Microphone.
func (f FFmpeg) Listen(ctx context.Context, card string, sound func(video.Sound)) error {
	program, err := f.find()
	if err != nil {
		return err
	}
	if !cardName.MatchString(card) {
		return fmt.Errorf("%q is no sound card", card)
	}
	return listen(ctx, program, []string{
		"-f", "alsa", "-thread_queue_size", "1024", "-channels", strconv.Itoa(video.SoundChannels),
		"-sample_rate", strconv.Itoa(video.SoundRate), "-i", "plughw:CARD=" + card,
	}, sound)
}

func listen(ctx context.Context, program string, input []string, sound func(video.Sound)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	said := &message{}
	args := append([]string{"-hide_banner", "-loglevel", "error", "-nostdin"}, input...)
	cmd := exec.CommandContext(ctx, program, append(args, "-f", "s16le", "-ac", strconv.Itoa(video.SoundChannels),
		"-ar", strconv.Itoa(video.SoundRate), "-flush_packets", "1", "pipe:1")...)
	cmd.Stderr = said
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start ffmpeg: %w", err)
	}
	const long = time.Second / 50
	for {
		b := make([]byte, piece)
		if _, err = io.ReadFull(out, b); err != nil {
			break
		}
		sound(video.Sound{At: time.Now().Add(-long), PCM: b})
	}
	cancel()
	wait := cmd.Wait()
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		err = wait
	}
	if err == nil {
		return errors.New("the sound card stopped")
	}
	return said.explain(err)
}

// Check logs at the start what will not work later.
func (f FFmpeg) Check() {
	program, err := f.find()
	if err == nil {
		var out []byte
		if out, err = exec.Command(program, "-hide_banner", "-h", "muxer=mp4").Output(); err == nil && !bytes.Contains(out, []byte("hybrid_fragmented")) {
			err = errors.New("ffmpeg is too old; recordings need 7.1 or newer")
		}
	}
	if err != nil {
		slog.Warn("videos cannot be recorded", "err", err)
	}
}
