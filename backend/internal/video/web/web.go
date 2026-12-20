// Package web serves what a browser fetches by address: live pictures,
// sound, photos and recorded videos. It only reads.
package web

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"uuid"

	"messwerk/internal/kernel"
	"messwerk/internal/video"
)

// patience is how long a viewer may take for one piece. A browser that went
// away without a word would otherwise be served for a quarter of an hour.
const patience = 10 * time.Second

// Handler serves /media/.
type Handler struct {
	Service *video.Service
	// Stop ends the open streams when the service stops.
	Stop <-chan struct{}
}

// Mount adds the addresses to mux.
func (h Handler) Mount(mux *http.ServeMux) {
	mux.HandleFunc("GET /media/live/{device}", h.live)
	mux.HandleFunc("GET /media/sound/{device}", h.sound)
	mux.HandleFunc("GET /media/photo/{device}", h.photo)
	mux.HandleFunc("GET /media/video/{id}", h.video)
}

func fail(w http.ResponseWriter, err error) {
	var e *kernel.Error
	switch {
	case !errors.As(err, &e):
		slog.Error("serve media", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	case e.Kind == kernel.NotFound:
		http.Error(w, e.Msg, http.StatusNotFound)
	default:
		http.Error(w, e.Msg, http.StatusConflict)
	}
}

// endless prepares an answer that goes on until somebody stops it.
func (h Handler) endless(w http.ResponseWriter, r *http.Request, kind string) (context.Context, func(parts ...[]byte) error, context.CancelFunc) {
	ctx, cancel := context.WithCancel(r.Context())
	if h.Stop != nil {
		go func() {
			select {
			case <-h.Stop:
				cancel()
			case <-ctx.Done():
			}
		}()
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no") // nginx must not collect it
	out := http.NewResponseController(w)
	return ctx, func(parts ...[]byte) error {
		// A test's recorder has no deadline.
		if err := out.SetWriteDeadline(time.Now().Add(patience)); err != nil && !errors.Is(err, http.ErrNotSupported) {
			return err
		}
		for _, p := range parts {
			if _, err := w.Write(p); err != nil {
				return err
			}
		}
		return out.Flush()
	}, cancel
}

const boundary = "picture"

func (h Handler) live(w http.ResponseWriter, r *http.Request) {
	ctx, send, cancel := h.endless(w, r, "multipart/x-mixed-replace; boundary="+boundary)
	defer cancel()
	first := true
	err := h.Service.Pictures(ctx, r.PathValue("device"), func(jpeg []byte) error {
		var begin []byte
		if first {
			first = false
			begin = []byte("--" + boundary + "\r\n")
		}
		head := fmt.Appendf(begin, "Content-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", len(jpeg))
		// A browser shows a picture when the next one begins, so its
		// beginning comes at once.
		return send(head, jpeg, []byte("\r\n--"+boundary+"\r\n"))
	})
	if first && kernel.Is(err, kernel.NotFound) {
		fail(w, err)
	}
}

func (h Handler) sound(w http.ResponseWriter, r *http.Request) {
	ctx, send, cancel := h.endless(w, r, "application/octet-stream")
	defer cancel()
	err := h.Service.Hear(ctx, r.PathValue("device"), func(p video.Sound) error { return send(p.PCM) })
	if kernel.Is(err, kernel.NotFound) {
		fail(w, err)
	}
}

func (h Handler) photo(w http.ResponseWriter, r *http.Request) {
	b, err := h.Service.Photo(r.PathValue("device"))
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}

// fileName makes a name fit for every file system.
func fileName(name string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, name) + ".mp4"
}

func (h Handler) video(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "there is no such video", http.StatusNotFound)
		return
	}
	d, path, err := h.Service.File(id)
	if err != nil {
		fail(w, err)
		return
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		http.Error(w, "this recording has no video", http.StatusNotFound)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	if d.State == video.Running {
		w.Header().Set("Cache-Control", "no-store") // it still grows
	}
	if r.URL.Query().Has("download") {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fileName(d.Name)}))
	}
	http.ServeContent(w, r, "", info.ModTime(), io.ReadSeeker(f))
}
