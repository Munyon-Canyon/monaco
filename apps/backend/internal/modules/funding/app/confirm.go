package app

import (
	"context"
	"errors"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
)

func (a App) ConfirmTransfers(ctx context.Context) error {
	type statuses = []ledger.OpStatus
	return errors.Join(
		a.eachOp(ctx, ledger.OpWithdraw, statuses{ledger.Created, ledger.Signing}, a.sendWithdrawal),
		a.eachOp(ctx, ledger.OpWithdraw, statuses{ledger.Submitted},
			func(ctx context.Context, op ledger.Op) error { return a.Cycle.Confirm(ctx, op.ID, withdrawal{a}) }),
		a.eachOp(ctx, ledger.OpBounce, statuses{ledger.Signing}, a.sendBounce),
		a.eachOp(ctx, ledger.OpBounce, statuses{ledger.Submitted}, a.confirmBounce),
		a.settleTopUps(ctx),
	)
}
