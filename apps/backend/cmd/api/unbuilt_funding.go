package main

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/funding/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/domain"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type unbuiltFunding struct{}

func (unbuiltFunding) TokenAccounts(context.Context, string) ([]app.TokenAccount, error) {
	return nil, notBuilt("the Solana client")
}

func (unbuiltFunding) TransactionsAfter(context.Context, string, string) ([]domain.Transaction, error) {
	return nil, notBuilt("the Solana client")
}

func (unbuiltFunding) Lamports(context.Context, string) (int64, error) {
	return 0, notBuilt("the Solana client")
}

func (unbuiltFunding) Broadcast(context.Context, []byte) error {
	return notBuilt("the Solana client")
}

func (unbuiltFunding) FinalizedHead(context.Context) (ledger.FinalizedHead, error) {
	return ledger.FinalizedHead{}, notBuilt("the Solana client")
}

func (unbuiltFunding) Status(context.Context, string, int64) (ledger.Sighting, error) {
	return ledger.Sighting{}, notBuilt("the Solana client")
}

func (unbuiltFunding) SignTransfer(context.Context, app.Transfer) (ledger.SignedTx, error) {
	return ledger.SignedTx{}, notBuilt("the relayer")
}

func (unbuiltFunding) SignTopUp(context.Context, string, int64) (ledger.SignedTx, error) {
	return ledger.SignedTx{}, notBuilt("the relayer")
}

func (unbuiltFunding) ReleaseSponsorship(context.Context, *db.Tx, uuid.UUID) error {
	return notBuilt("the relayer")
}

func wait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return errs.WrapCode(ctx.Err(), errs.Unavailable, errs.Unavailable, "wait")
	case <-time.After(d):
		return nil
	}
}
