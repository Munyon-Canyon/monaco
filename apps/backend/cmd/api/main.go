package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger"
	"github.com/monaco/monaco/apps/backend/internal/modules/notify"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx := context.Background()
	if err := run(ctx, log); err != nil {
		log.ErrorContext(ctx, "api stopped", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(ctx context.Context, log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	usdc := os.Getenv("USDC_MINT")
	if usdc == "" {
		return errs.New(errs.InvalidInput, "USDC_MINT is not set")
	}
	uow, err := db.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer uow.Close()

	mux := http.NewServeMux()
	book := ledger.New(uow, unbuiltChain{}, time.Now)
	people := identity.New(identity.Deps{
		UoW: uow, Privy: unbuilt{}, Balances: treasury.NewBalances(book.Store, book.Reader, usdc),
		Photos: unbuilt{}, Log: log, Now: time.Now,
	})
	pushes := notify.New(notify.Deps{
		UoW: uow, Authenticate: people.Authenticate, Users: people.Users, Devices: people.Devices,
		APNS: unbuilt{}, Log: log, Now: time.Now,
	})
	operators := newOps(uow, people, log)
	cabals := cabal.New(cabal.Deps{
		UoW: uow, Authenticate: people.Authenticate, People: people.Users, Admins: people.Users, Blocks: people.Blocks,
		Wallets: people.Wallets, PotWallets: unbuiltCabal{}, Treasury: unbuiltCabal{}, Pictures: unbuilt{},
		GlobalPause: operators.GlobalPause, Log: log, Now: time.Now,
	})
	money := newFunding(uow, usdc, book, people, cabals, log)
	pots := newTreasury(uow, usdc, book, people, cabals, money.TopUps, log)
	trades := newTrading(uow, usdc, book, people, cabals, money.TopUps, log)
	talk := newSocial(uow, people, cabals, log)
	boards := newRanking(uow, people, cabals, talk, log)
	for _, routes := range []map[string]http.Handler{
		people.Routes, pushes.Routes, cabals.Routes, pots.Routes, trades.Routes, talk.Routes, boards.Routes,
		money.Routes, operators.Routes,
	} {
		for pattern, handler := range routes {
			mux.Handle(pattern, handler)
		}
	}
	for pattern, handler := range governanceRoutes(uow, people, cabals, log) {
		mux.Handle(pattern, handler)
	}
	server := &http.Server{
		Addr:              cmp.Or(os.Getenv("API_ADDR"), ":8080"),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
	}
	stopped := make(chan error, 1)
	go func() {
		<-ctx.Done()
		drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		stopped <- server.Shutdown(drain)
	}()
	log.InfoContext(ctx, "api listening", slog.String("addr", server.Addr))
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return <-stopped
}
