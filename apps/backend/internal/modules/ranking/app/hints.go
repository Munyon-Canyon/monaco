package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type Hint struct {
	Type    string     `json:"type"`
	At      time.Time  `json:"at"`
	CabalID *uuid.UUID `json:"cabal_id,omitempty"`
}

type Hints struct{ Publisher Publisher }

func (h Hints) OnSnapshotWritten(ctx context.Context, envelope events.Envelope) error {
	snapshot, err := events.Decode[contract.SnapshotWritten](envelope.Event)
	if err != nil {
		return err
	}
	hint := Hint{Type: "leaderboard.refresh", At: snapshot.At}
	if err := h.Publisher.Publish(ctx, "leaderboard", hint); err != nil {
		return errs.Wrap(err, "publish the leaderboard hint")
	}
	for _, cabalID := range snapshot.CabalIDs {
		hint.CabalID = &cabalID
		if err := h.Publisher.Publish(ctx, "cabal:"+cabalID.String(), hint); err != nil {
			return errs.Wrap(err, "publish a cabal hint")
		}
	}
	return nil
}
