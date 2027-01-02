package app

import (
	"context"
	"encoding/json"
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
	messageID := envelope.ID.String()
	if err := h.publish(ctx, "leaderboard", messageID, hint); err != nil {
		return err
	}
	for _, cabalID := range snapshot.CabalIDs {
		hint.CabalID = &cabalID
		if err := h.publish(ctx, "cabal:"+cabalID.String(), messageID, hint); err != nil {
			return err
		}
	}
	return nil
}

func (h Hints) publish(ctx context.Context, channel, messageID string, hint Hint) error {
	body, err := json.Marshal(hint)
	if err != nil {
		return errs.Wrap(err, "encode hint")
	}
	return errs.Wrap(h.Publisher.Publish(ctx, channel, messageID, body), "publish a hint to "+channel)
}
