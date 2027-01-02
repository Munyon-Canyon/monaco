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
	"github.com/monaco/monaco/apps/backend/internal/modules/funding"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger"
	"github.com/monaco/monaco/apps/backend/internal/modules/market"
	"github.com/monaco/monaco/apps/backend/internal/modules/notify"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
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
	uow, err := db.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer uow.Close()

	mux := http.NewServeMux()
	people := identity.New(identity.Deps{
		UoW: uow, Privy: unbuilt{}, Balances: unbuilt{}, Photos: unbuilt{}, Log: log, Now: time.Now,
	})
	for pattern, handler := range people.Routes {
		mux.Handle(pattern, handler)
	}
	for pattern, handler := range notify.New(notify.Deps{
		UoW: uow, Authenticate: people.Authenticate, Users: people.Users, Devices: people.Devices,
		APNS: unbuilt{}, Log: log, Now: time.Now,
	}).Routes {
		mux.Handle(pattern, handler)
	}
	cabals := cabal.New(cabal.Deps{
		UoW: uow, Authenticate: people.Authenticate, People: people.Users, Admins: people.Users, Blocks: people.Blocks,
		Wallets: people.Wallets, PotWallets: unbuiltCabal{}, Treasury: unbuiltCabal{}, Pictures: unbuilt{},
		GlobalPause: unbuiltCabal{}, Log: log, Now: time.Now,
	})
	for pattern, handler := range cabals.Routes {
		mux.Handle(pattern, handler)
	}
	for pattern, handler := range newRanking(uow, people, cabals, log).Routes {
		mux.Handle(pattern, handler)
	}
	stocks := market.New(market.Deps{UoW: uow, Now: time.Now, Log: log})
	book := ledger.New(uow, unbuiltFunding{}, time.Now)
	for pattern, handler := range funding.New(funding.Deps{
		UoW: uow, Authenticate: people.Authenticate, Ledger: book.Store, Reader: book.Reader,
		Cycle: book.Cycle, Wallets: people.Wallets, Chain: unbuiltFunding{}, Signer: unbuiltFunding{},
		Assets: stocks.Assets, Prices: stocks.Prices, Pauses: cabals.Lifecycle, USDC: os.Getenv("USDC_MINT"),
		WebhookSecret: os.Getenv("SOLANA_WEBHOOK_SECRET"), Log: log, Now: time.Now, Wait: wait,
	}).Routes {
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
