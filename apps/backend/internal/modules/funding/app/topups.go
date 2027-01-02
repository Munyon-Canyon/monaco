package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/funding/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const (
	rentFloorLamports  = 2_000_000
	rentTargetLamports = 4_000_000
	maxTopUpsPerDay    = 3
	topUpPollEvery     = 2 * time.Second
	topUpPolls         = 30
	expiryRecheck      = 30 * time.Second
)

func (a App) EnsureRent(ctx context.Context, address string) error {
	for range maxTopUpsPerDay + 1 {
		topUp, isNeeded, err := a.startTopUp(ctx, address)
		if errs.CodeOf(err) == ledger.LiveTopUpExists {
			continue
		}
		if err != nil || !isNeeded {
			return err
		}
		return a.awaitTopUp(ctx, topUp)
	}
	return errs.NewCode(errs.Unavailable, contract.TopUpPending, "other SOL top-ups keep getting in first")
}

func (a App) awaitTopUp(ctx context.Context, topUp ledger.ChainTx) error {
	for range topUpPolls {
		status, err := a.settleTopUp(ctx, topUp)
		if err != nil {
			return err
		}
		switch status {
		case ledger.ChainLanded:
			return nil
		case ledger.ChainFailed, ledger.ChainExpired:
			return errs.NewCode(errs.Unavailable, contract.TopUpPending, "the SOL top-up did not land")
		case ledger.ChainSigned, ledger.ChainSent:
		}
		if err := a.Wait(ctx, topUpPollEvery); err != nil {
			return errs.Wrap(err, "wait for the SOL top-up")
		}
	}
	return errs.NewCode(errs.Unavailable, contract.TopUpPending, "the SOL top-up has not landed yet")
}

func (a App) startTopUp(ctx context.Context, address string) (topUp ledger.ChainTx, isNeeded bool, err error) {
	dayAgo := a.Now().Add(-24 * time.Hour)
	sent, err := a.Ledger.CountTopUps(ctx, a.UoW, address, dayAgo)
	if err != nil {
		return ledger.ChainTx{}, false, err
	}
	live, isLive, err := a.liveTopUp(ctx, address)
	if err != nil {
		return ledger.ChainTx{}, false, err
	}
	lamports, err := a.Chain.Lamports(ctx, address)
	if err != nil {
		return ledger.ChainTx{}, false, rpcError(err, "read SOL balance")
	}
	if lamports >= rentFloorLamports || isLive {
		return live, lamports < rentFloorLamports, nil
	}
	if sent >= maxTopUpsPerDay {
		a.Log.ErrorContext(ctx, "a wallet used up its SOL top-ups for the day", slog.String("address", address))
		return ledger.ChainTx{}, false, errs.NewCode(
			errs.RateLimited,
			contract.TopUpLimit,
			"too many SOL top-ups in a day",
		)
	}
	signed, err := a.Signer.SignTopUp(ctx, address, rentTargetLamports-lamports)
	if err != nil {
		return ledger.ChainTx{}, false, signerError(err, "sign SOL top-up")
	}
	topUp = ledger.ChainTx{
		Status: ledger.ChainSigned, Bytes: signed.Bytes, Signature: signed.Signature,
		LastValidBlockHeight: signed.LastValidBlockHeight,
	}
	err = a.UoW.Do(ctx, func(tx *db.Tx) (err error) {
		topUp.ID, err = a.Ledger.SaveSignedTopUp(ctx, tx, address, signed)
		if err != nil {
			return err
		}
		saved, err := a.Ledger.CountTopUps(ctx, tx, address, dayAgo)
		if err == nil && saved != sent+1 {
			err = errs.NewCode(
				errs.Conflict,
				ledger.LiveTopUpExists,
				"another SOL top-up landed since the balance was read",
			)
		}
		return err
	})
	return topUp, err == nil, err
}

func (a App) liveTopUp(ctx context.Context, address string) (ledger.ChainTx, bool, error) {
	live, err := a.Ledger.LiveTopUps(ctx, a.UoW)
	for _, topUp := range live {
		if topUp.Destination == address {
			return topUp, true, nil
		}
	}
	return ledger.ChainTx{}, false, err
}

func (a App) settleTopUps(ctx context.Context) error {
	live, err := a.Ledger.LiveTopUps(ctx, a.UoW)
	failures := make([]error, 0, len(live)+1)
	failures = append(failures, err)
	for _, topUp := range live {
		_, err := a.settleTopUp(ctx, topUp)
		failures = append(failures, err)
	}
	return errors.Join(failures...)
}

func (a App) settleTopUp(ctx context.Context, topUp ledger.ChainTx) (ledger.ChainStatus, error) {
	head, err := a.Chain.FinalizedHead(ctx)
	if err != nil {
		return "", rpcError(err, "read finalized head")
	}
	sighting, err := a.Chain.Status(ctx, topUp.Signature, head.Slot)
	if err != nil {
		return "", rpcError(err, "read top-up status")
	}
	isPastHeight := head.BlockHeight > topUp.LastValidBlockHeight
	if sighting.State != ledger.SightingMissing || !isPastHeight {
		a.Memory.forgetMiss(topUp.ID)
	}
	switch sighting.State {
	case ledger.SightingFinalized:
		return a.markTopUp(ctx, topUp, ledger.ChainResult{Status: ledger.ChainLanded, Landing: sighting.Landing})
	case ledger.SightingRejected:
		return a.markTopUp(ctx, topUp, ledger.ChainResult{Status: ledger.ChainFailed, Reason: sighting.Reason})
	case ledger.SightingMissing:
		if !isPastHeight {
			return topUp.Status, rpcError(a.Chain.Broadcast(ctx, topUp.Bytes), "broadcast top-up")
		}
		now := a.Now()
		if now.Sub(a.Memory.firstMiss(topUp.ID, now)) >= expiryRecheck {
			return a.markTopUp(ctx, topUp, ledger.ChainResult{
				Status: ledger.ChainExpired, Reason: "missing twice after its last valid block height",
			})
		}
	case ledger.SightingPending:
	}
	return topUp.Status, nil
}

func (a App) markTopUp(
	ctx context.Context, topUp ledger.ChainTx, result ledger.ChainResult,
) (ledger.ChainStatus, error) {
	err := a.UoW.Do(ctx, func(tx *db.Tx) error {
		isMarked, err := a.Ledger.MarkChain(ctx, tx, topUp.ID, topUp.Status, result)
		if err != nil || !isMarked || result.Status == ledger.ChainLanded {
			return err
		}
		return a.Signer.ReleaseSponsorship(ctx, tx, topUp.ID)
	})
	if err != nil {
		return "", err
	}
	a.Memory.forgetMiss(topUp.ID)
	return result.Status, nil
}
