package app_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/fundingtest"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity"
	identitycontract "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger"
	ledgercontract "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract/ledgertest"
	"github.com/monaco/monaco/apps/backend/internal/modules/market"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

const usdc = "USDC"

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func deliver(t *testing.T, a app.App) {
	t.Helper()
	handlers := map[string][]func(context.Context, events.Envelope) error{
		contract.WalletBalanceRose{}.EventType(): {
			a.OnBalanceRose(identitycontract.UserOwner, a.CreditDeposit),
			a.OnBalanceRose(identitycontract.CabalOwner, a.DetectExternalDeposit),
		},
		contract.ExternalDepositDetected{}.EventType(): {a.Bounce},
	}
	for range 2 {
		rows, err := a.UoW.Query(t.Context(), `SELECT id, type, version, subject, payload FROM events`)
		must(t, err)
		all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (e events.Envelope, err error) {
			err = row.Scan(&e.ID, &e.Type, &e.Version, &e.Subject, &e.Payload)
			return e, err
		})
		must(t, err)
		for _, event := range all {
			for _, handle := range handlers[event.Type] {
				must(t, handle(t.Context(), event))
			}
		}
	}
	must(t, a.ConfirmTransfers(t.Context()))
}

func TestFlowMain(t *testing.T) {
	t.Parallel()
	ctx, uow, chain := t.Context(), db.New(testkit.DB(t)), fundingtest.NewChain()
	anaAddress, potAddress, outside := fundingtest.Address(1), fundingtest.Address(2), fundingtest.Address(3)
	var started time.Time
	var ana uuid.UUID
	must(t, uow.QueryRow(ctx, `WITH ana AS (INSERT INTO users (privy_user_id) VALUES ('ana') RETURNING id),
		pot AS (INSERT INTO cabals (name, creator_id, join_code, join_mode, voter_mode, threshold, proposal_expiry_seconds)
			SELECT 'The pot', id, 'ABCDEFGH', 'open', 'all', 'majority', 3600 FROM ana RETURNING id),
		ana_wallet AS (INSERT INTO wallets (owner_kind, user_id, privy_wallet_id, address)
			SELECT 'user', id, 'ana', $1 FROM ana),
		pot_wallet AS (INSERT INTO wallets (owner_kind, cabal_id, privy_wallet_id, address)
			SELECT 'cabal', id, 'pot', $2 FROM pot)
		SELECT id, now() FROM ana`, anaAddress, potAddress).Scan(&ana, &started))
	now := func() time.Time { return started }
	book := ledger.New(uow, chain, now)
	stocks := market.New(market.Deps{UoW: uow, Now: now, Log: slog.Default()})
	a := app.App{
		UoW:     uow,
		Ledger:  book.Store,
		Reader:  book.Reader,
		Cycle:   book.Cycle,
		Wallets: identity.New(identity.Deps{UoW: uow, Now: now}).Wallets,
		Chain:   chain,
		Signer:  chain,
		Assets:  stocks.Assets,
		Prices:  stocks.Prices,
		Pauses:  cabal.New(cabal.Deps{UoW: uow, Now: now}).Lifecycle,
		USDC:    usdc,
		Log:     slog.Default(),
		Now:     now,
		Memory:  app.NewMemory(),
	}

	chain.Pay(outside, anaAddress, usdc, 50_000_000)
	chain.Pay(outside, potAddress, usdc, 7_000_000)
	must(t, a.ReceiveBalanceWebhook(ctx, []string{anaAddress, potAddress}))
	deliver(t, a)

	want := app.WithdrawalRequest{
		UserID: ana, ClientKey: "one", Amount: ledgercontract.NewAmount(20_000_000), Address: outside,
	}
	authorization, err := a.AuthorizeWithdrawal(ctx, want, started)
	must(t, err)
	_, err = a.Withdraw(ctx, want, authorization.ID)
	must(t, err)
	deliver(t, a)

	cash, err := book.Reader.Balance(ctx, uow, ledgercontract.User(ana), ledgercontract.Wallet, usdc)
	must(t, err)
	got := []int64{cash.Big().Int64(), chain.Balance(anaAddress, usdc), chain.Balance(potAddress, usdc)}
	if got[0] != 30_000_000 || got[1] != 30_000_000 || got[2] != 0 {
		t.Errorf("cash in the book, cash on chain and pot on chain are %d, want 30000000, 30000000 and 0", got)
	}
	ledgertest.Check(t, uow)
}
