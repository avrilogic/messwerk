// Package server puts the pieces together. It is the only package that knows
// every module and its adapters.
package server

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"sync"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	"messwerk/gen/messwerk/v1/messwerkv1connect"
	"messwerk/internal/access"
	accessfile "messwerk/internal/access/file"
	accessrpc "messwerk/internal/access/rpc"
	benchrpc "messwerk/internal/bench/rpc"
	"messwerk/internal/logic"
	logicdemo "messwerk/internal/logic/demo"
	"messwerk/internal/logic/fx2lafw"
	logicmcp "messwerk/internal/logic/mcp"
	logicrpc "messwerk/internal/logic/rpc"
	logicweb "messwerk/internal/logic/web"
	"messwerk/internal/meter"
	meterdemo "messwerk/internal/meter/demo"
	meterfile "messwerk/internal/meter/file"
	"messwerk/internal/meter/hantek365"
	metermcp "messwerk/internal/meter/mcp"
	meterrpc "messwerk/internal/meter/rpc"
	"messwerk/internal/platform/config"
	"messwerk/internal/platform/mcpx"
	"messwerk/internal/platform/password"
	"messwerk/internal/platform/rpcx"
	"messwerk/internal/platform/webui"
	"messwerk/internal/scope"
	scopedemo "messwerk/internal/scope/demo"
	scopefile "messwerk/internal/scope/file"
	"messwerk/internal/scope/hantek6022"
	scopemcp "messwerk/internal/scope/mcp"
	scoperpc "messwerk/internal/scope/rpc"
	"messwerk/internal/video"
	videodemo "messwerk/internal/video/demo"
	"messwerk/internal/video/ffmpeg"
	videofile "messwerk/internal/video/file"
	videomcp "messwerk/internal/video/mcp"
	videorpc "messwerk/internal/video/rpc"
	"messwerk/internal/video/v4l2"
	videoweb "messwerk/internal/video/web"
)

// beat is how often the video module looks after what is late.
const beat = 250 * time.Millisecond

// instructions tell an agent what this is.
const instructions = "messwerk is a workbench: a multimeter, an oscilloscope, a logic analyzer and video devices such as a microscope, all real and connected to one computer. " +
	"Each may be unplugged; a tool then says so. You cannot move probes, press buttons on the instruments or plug something in: ask the person at the bench. " +
	"People use the same instruments at the same time through the web page and see every change you make. " +
	"The oscilloscope and the logic analyzer may be the same box (Hantek DSO-6022BL): a person has to press its button H/P and plug it in again to change between them. " +
	"Never ask anybody to connect mains voltage to the oscilloscope: its ground is the computer's ground."

func now() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

// Access wires the access module; the command line uses it alone.
func Access(cfg config.Config) *access.Service {
	return &access.Service{Store: accessfile.Store(filepath.Join(cfg.Data, "access.json")), Secrets: password.New(), Now: now}
}

// devices are the parts that touch the outside: real ones or simulated.
type devices struct {
	meter      meter.Device
	scope      scope.Device
	logic      logic.Device
	video      video.Devices
	microphone video.Microphone
}

func plug(cfg config.Config, encoder ffmpeg.FFmpeg) devices {
	if cfg.Demo {
		v := videodemo.New()
		return devices{meterdemo.New(), scopedemo.New(), logicdemo.New(), v, v}
	}
	return devices{hantek365.New(), hantek6022.New(cfg.ScopeFirmware), fx2lafw.New(cfg.LogicFirmware), &v4l2.Devices{}, encoder}
}

// New returns what serves the API, the probes, media and the web app, and
// runs the devices until ctx ends. Call wait after that: it returns when
// every recording is complete. app may be nil.
func New(ctx context.Context, cfg config.Config, app fs.FS) (h http.Handler, wait func(), err error) {
	in := func(name string) string { return filepath.Join(cfg.Data, name) }
	videos, err := videofile.NewStore(in("videos"), in("video.json"))
	if err != nil {
		return nil, nil, fmt.Errorf("the data folder (MESSWERK_DATA) cannot be used: %w", err)
	}
	encoder := ffmpeg.FFmpeg{Program: cfg.FFmpeg}
	encoder.Check()
	d := plug(cfg, encoder)
	ticker := time.NewTicker(beat)

	meters := &meter.Service{
		Device: d.meter, Store: meterfile.NewStore(in("recordings")), Settings: meterfile.Settings(in("meter.json")), Now: now, NewID: uuid.NewV7,
	}
	scopes := scope.NewService(d.scope, scopefile.Store(in("scope.json")))
	analyzer := logic.NewService(d.logic, now)
	cameras := &video.Service{
		Devices: d.video, Microphone: d.microphone, Recorder: encoder, Store: videos, Now: now, NewID: uuid.NewV7, Ticks: ticker.C,
	}
	var running sync.WaitGroup
	for _, run := range []func(context.Context){meters.Run, scopes.Run, analyzer.Run, cameras.Run} {
		running.Go(func() { run(ctx) })
	}
	wait = func() {
		running.Wait()
		ticker.Stop()
	}

	guard := accessrpc.Handler{Service: Access(cfg), TrustProxy: cfg.TrustProxy, Demo: cfg.Demo}
	rpc := connect.NewServer(rpcx.MapErrors, guard.Guard)
	messwerkv1connect.RegisterAccessServiceHandler(rpc, guard)
	messwerkv1connect.RegisterBenchServiceHandler(rpc, benchrpc.Handler{Look: look(meters, scopes, analyzer, cameras), Stop: ctx.Done()})
	messwerkv1connect.RegisterMeterServiceHandler(rpc, meterrpc.Handler{Service: meters, Stop: ctx.Done()})
	messwerkv1connect.RegisterScopeServiceHandler(rpc, scoperpc.Handler{Service: scopes, Stop: ctx.Done()})
	messwerkv1connect.RegisterLogicServiceHandler(rpc, logicrpc.Handler{Service: analyzer, Stop: ctx.Done()})
	messwerkv1connect.RegisterVideoServiceHandler(rpc, videorpc.Handler{Service: cameras, Stop: ctx.Done()})

	mux := http.NewServeMux()
	connecthttp.Mount(mux, rpc, connecthttp.WithReadMaxBytes(1<<20))
	logicweb.Handler{Service: analyzer}.Mount(mux)
	videoweb.Handler{Service: cameras, Stop: ctx.Done()}.Mount(mux)

	agents := mcpx.New(ctx, "1", instructions)
	metermcp.Register(agents, meters)
	scopemcp.Register(agents, scopes)
	logicmcp.Register(agents, analyzer)
	videomcp.Register(agents, cameras)
	mux.Handle("/mcp", agents.Handler(guard.CheckRequest))

	ok := func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }
	mux.HandleFunc("GET /healthz", ok)
	mux.HandleFunc("GET /readyz", ok)
	if app != nil {
		mux.Handle("/", webui.Handler(app))
	}
	// A page of another site must not operate the bench.
	return headers(http.NewCrossOriginProtection().Handler(mux)), wait, nil
}

// headers every answer carries.
func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		// Nor may it show the live pictures.
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
