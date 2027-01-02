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
	"github.com/monaco/monaco/apps/backend/internal/modules/market"
	"github.com/monaco/monaco/apps/backend/internal/modules/notify"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/app"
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
	stocks := market.New(market.Deps{UoW: uow, Log: log, Now: time.Now})
	pushes := notify.New(notify.Deps{
		UoW: uow, Authenticate: people.Authenticate, Users: people.Users, Devices: people.Devices,
		APNS: unbuilt{}, Log: log, Now: time.Now,
	})
	groups := cabal.New(cabal.Deps{
		UoW: uow, Authenticate: people.Authenticate, People: people.Users, Admins: people.Users, Blocks: people.Blocks,
		Wallets: people.Wallets, PotWallets: unbuiltCabal{}, Treasury: unbuiltCabal{}, Pictures: unbuilt{},
		GlobalPause: unbuiltCabal{}, Log: log, Now: time.Now,
	})
	pots := treasury.New(treasury.Deps{Authenticate: people.Authenticate, App: app.App{
		UoW:       uow,
		Store:     book.Store,
		Reader:    book.Reader,
		Cycle:     book.Cycle,
		Users:     people.Users,
		Wallets:   people.Wallets,
		Cabals:    groups.Cabals,
		Members:   groups.Members,
		Lifecycle: groups.Lifecycle,
		WindDowns: unbuilt{},
		Catalog:   unbuilt{},
		Prices:    stocks.Prices,
		Transfers: unbuilt{},
		Rent:      unbuilt{},
		USDC:      usdc,
		Log:       log,
		Now:       time.Now,
	}})
	for _, routes := range []map[string]http.Handler{people.Routes, pushes.Routes, groups.Routes, pots.Routes} {
		for pattern, handler := range routes {
			mux.Handle(pattern, handler)
		}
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
