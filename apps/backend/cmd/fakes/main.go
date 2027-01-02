package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/config"
	"github.com/monaco/monaco/apps/backend/internal/platform/observability"
	"github.com/monaco/monaco/apps/backend/internal/platform/observability/boundary"
	"github.com/monaco/monaco/apps/backend/internal/testkit/fakes"
	"github.com/monaco/monaco/apps/backend/internal/testkit/fakes/multichain"
	"github.com/monaco/monaco/apps/backend/internal/testkit/localenv"
)

const defaultAddr = "127.0.0.1:8099"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "env" {
		printLocalEnv(os.Environ(), os.Stdout)
		return
	}
	if !start() {
		os.Exit(1)
	}
}

func start() bool {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	ctx = observability.WithLogger(ctx, observability.NewLogger(config.Config{}, os.Stderr))
	if err := run(ctx, os.Environ()); err != nil {
		boundary.Stopped(ctx, "fakes", err)
		return false
	}
	return true
}

func listenAddr(environ []string) string {
	addr := defaultAddr
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, "FAKES_ADDR="); ok && v != "" {
			addr = v
		}
	}
	return addr
}

func printLocalEnv(environ []string, w io.Writer) {
	set := map[string]bool{}
	for _, kv := range environ {
		k, _, _ := strings.Cut(kv, "=")
		set[k] = true
	}
	local := []string{
		"MONACO_ENV=local",
		"DATABASE_URL=postgres://monaco:monaco@localhost:54322/monaco?sslmode=disable",
		"NATS_URL=nats://localhost:4222",
		"MONACO_DEV_TOKEN_KEY=" + auth.PlaceholderDevTokenKey,
		"APP_STORE_URL=https://apps.apple.com/app/id6820853661",
	}
	for _, kv := range append(local, localenv.Backend("http://"+listenAddr(environ))...) {
		k, v, _ := strings.Cut(kv, "=")
		if !set[k] {
			_, _ = fmt.Fprintf(w, "export %s='%s'\n", k, strings.ReplaceAll(v, "'", `'\''`))
		}
	}
}

func run(ctx context.Context, environ []string) error {
	addr := listenAddr(environ)
	ln, err := new(net.ListenConfig).Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}
	observability.Info(ctx, observability.BootListening, slog.String("service", "fakes"),
		slog.String("addr", ln.Addr().String()))
	return serve(ctx, ln)
}

func handler() http.Handler {
	mux := http.NewServeMux()
	multichain.New().Mount(mux)
	srv := fakes.New()
	if os.Getenv("FAKES_JOURNEY") == "1" {
		srv.ForJourneys()
	}
	mux.Handle("/", srv)
	return mux
}

func serve(ctx context.Context, ln net.Listener) error {
	srv := &http.Server{Handler: handler(), ReadHeaderTimeout: 5 * time.Second}
	closed := make(chan error, 1)
	stop := context.AfterFunc(ctx, func() { closed <- srv.Close() })
	defer stop()
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	if err := <-closed; err != nil {
		return fmt.Errorf("close: %w", err)
	}
	return nil
}
