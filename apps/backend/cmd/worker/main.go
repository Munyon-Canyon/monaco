package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/monaco/monaco/apps/backend/cmd/internal/wire"
	"github.com/monaco/monaco/apps/backend/internal/platform/poller"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx := context.Background()
	if err := run(ctx, log); err != nil {
		log.ErrorContext(ctx, "worker stopped", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(ctx context.Context, log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	backend, err := wire.Open(ctx, log)
	if err != nil {
		return fmt.Errorf("open backend: %w", err)
	}
	defer backend.UoW.Close()
	jobs, err := backend.Jobs()
	if err != nil {
		return fmt.Errorf("list jobs: %w", err)
	}
	poller.Runner{UoW: backend.UoW, Log: log}.Run(ctx, jobs)
	return nil
}
