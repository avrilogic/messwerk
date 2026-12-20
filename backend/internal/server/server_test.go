package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"messwerk/internal/platform/config"
	"messwerk/internal/server"
)

func serve(t *testing.T, cfg config.Config) http.Handler {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	h, wait, err := server.New(ctx, cfg, fstest.MapFS{"index.html": {Data: []byte("the app")}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); wait() })
	return h
}

type call struct {
	method, path, body string
	code               int
	want               string
}

func check(t *testing.T, h http.Handler, calls ...call) {
	t.Helper()
	for _, c := range calls {
		r := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.code || !strings.Contains(w.Body.String(), c.want) {
			t.Errorf("%s %s: %d %q, want %d %q", c.method, c.path, w.Code, w.Body, c.code, c.want)
		}
	}
}

// The API tests (webui/tests/api) run without the web app, so this one puts
// both together.
func TestAppAndAPITogether(t *testing.T) {
	h := serve(t, config.Config{Demo: true, Data: t.TempDir(), FFmpeg: "ffmpeg"})
	check(t, h,
		call{"GET", "/", "", 200, "the app"},
		call{"GET", "/recordings/1", "", 200, "the app"},
		call{"POST", "/", "{}", 405, "method not allowed"},
		call{"GET", "/healthz", "", 200, "ok"},
		call{"GET", "/readyz", "", 200, "ok"},
		call{"GET", "/media/photo/nothing", "", 404, "not plugged in"},
		call{"GET", "/media/live/nothing", "", 404, "not plugged in"},
		call{"GET", "/media/video/..%2f..%2fsecret", "", 404, "no such video"},
		call{"POST", "/messwerk.v1.AccessService/GetAccess", "{}", 200, `"mayOperate":true`},
	)
}

// What changes something needs the password, also in a service somebody adds
// later; what only reads does not.
func TestGuard(t *testing.T) {
	h := serve(t, config.Config{Demo: true, Data: t.TempDir(), FFmpeg: "ffmpeg"})
	check(t, h,
		call{"POST", "/messwerk.v1.AccessService/SetPassword", `{"password":"correct horse"}`, 200, "{}"},
		call{"POST", "/messwerk.v1.AccessService/GetAccess", "{}", 200, `"passwordSet":true`},
		call{"POST", "/messwerk.v1.AccessService/SetPassword", "{}", 401, "enter the password"},
		call{"POST", "/messwerk.v1.ScopeService/RunScope", "{}", 401, "enter the password"},
		call{"POST", "/messwerk.v1.MeterService/SelectMeterMode", "{}", 401, "enter the password"},
		call{"POST", "/messwerk.v1.MeterService/DeleteRecording", "{}", 401, "enter the password"},
		call{"POST", "/messwerk.v1.VideoService/StartVideo", "{}", 401, "enter the password"},
		call{"POST", "/messwerk.v1.VideoService/ConfigureVideo", "{}", 401, "enter the password"},
		call{"POST", "/messwerk.v1.MeterService/ListRecordings", "{}", 200, "{}"},
		call{"POST", "/messwerk.v1.VideoService/ListVideos", "{}", 200, "{}"},
	)
}
