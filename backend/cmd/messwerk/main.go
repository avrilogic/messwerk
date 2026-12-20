// Command messwerk runs the service.
//
//	messwerk serve            serve the web app and run the instruments
//	messwerk remove-password  let everybody on the network operate again
//	messwerk healthcheck      ask the running service whether it is ready
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"messwerk/internal/platform/config"
	"messwerk/internal/platform/webui"
	"messwerk/internal/server"
)

const usage = `usage:
  messwerk serve
  messwerk remove-password
  messwerk healthcheck

Settings come from MESSWERK_* environment variables (docu/configuration.md).`

// version is the commit; deploy/build.sh sets it.
var version = "dev"

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "messwerk:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	var command string
	if len(args) > 0 {
		command = args[0]
	}
	switch command {
	case "serve":
		return serve(ctx)
	case "remove-password":
		return removePassword()
	case "healthcheck":
		return healthcheck(ctx)
	}
	return errors.New(usage)
}

// removePassword is for whoever forgot it. The running service notices at
// once.
func removePassword() error {
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	if _, err := server.Access(cfg).SetPassword(""); err != nil {
		return err
	}
	fmt.Println("the password is gone; everybody on the network may operate")
	return nil
}

func serve(ctx context.Context) error {
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	app := webui.Embedded()
	if app == nil {
		slog.Warn("no web app built in; serving the API only")
	}
	// The devices stop after the last call was answered, or when the server
	// cannot listen.
	devices, stop := context.WithCancel(ctx)
	defer stop()
	handler, wait, err := server.New(devices, cfg, app)
	if err != nil {
		return err
	}
	defer func() {
		stop()
		wait() // a video that is being recorded becomes complete
	}()
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	slog.Info("messwerk is listening", "addr", cfg.Addr, "version", version)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	// Streams end with the devices; this is for the calls that are under way.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}

// healthcheck asks the local service's /readyz.
func healthcheck(ctx context.Context) error {
	addr := os.Getenv("MESSWERK_ADDR")
	if addr == "" {
		addr = ":8830"
	}
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/readyz", nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("readyz answered %d", res.StatusCode)
	}
	return nil
}
