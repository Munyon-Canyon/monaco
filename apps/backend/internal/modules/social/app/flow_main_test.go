package app_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	governance "github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/domain"
	trading "github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

type everyoneActive struct{ identity.Users }

func (everyoneActive) Profiles(
	_ context.Context, _ db.Querier, ids []uuid.UUID,
) (map[uuid.UUID]identity.Profile, error) {
	profiles := map[uuid.UUID]identity.Profile{}
	for _, id := range ids {
		profiles[id] = identity.Profile{ID: id, Standing: identity.Active}
	}
	return profiles, nil
}

func (everyoneActive) Standing(context.Context, db.Querier, uuid.UUID) (identity.Standing, error) {
	return identity.Active, nil
}

type nobodyBlocked struct{ identity.Blocks }

func (nobodyBlocked) IsBlockedEither(context.Context, db.Querier, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}

func (nobodyBlocked) BlockedEither(context.Context, db.Querier, uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}

type (
	otherCabalCalls  = cabal.Cabals
	otherMemberCalls = cabal.Members
)

type oneCabal struct{ otherMemberCalls }

type activeCabals struct{ otherCabalCalls }

func (activeCabals) Cabals(
	_ context.Context, _ db.Querier, ids []uuid.UUID,
) (map[uuid.UUID]cabal.Cabal, error) {
	cabals := map[uuid.UUID]cabal.Cabal{}
	for _, id := range ids {
		cabals[id] = cabal.Cabal{ID: id, Status: cabal.Active}
	}
	return cabals, nil
}

func (oneCabal) IsMember(context.Context, db.Querier, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}

type noProposals struct{ governance.Proposals }

type noTrades struct{}

func (noTrades) Cards(context.Context, db.Querier, []uuid.UUID) (map[uuid.UUID]trading.Card, error) {
	return map[uuid.UUID]trading.Card{}, nil
}

type channel struct {
	app.Realtime
	sent []string
}

func (c *channel) Publish(_ context.Context, name, _ string, _ json.RawMessage) error {
	c.sent = append(c.sent, name)
	return nil
}

func must[T any](t *testing.T) func(value T, err error) T {
	t.Helper()
	return func(value T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
}

func deliver(t *testing.T, a app.App, name string, event events.Envelope) {
	t.Helper()
	consumers := a.Consumers()
	at := slices.IndexFunc(consumers, func(c app.Consumer) bool { return c.Name == name })
	if err := a.UoW.Do(t.Context(), func(tx *db.Tx) error {
		return consumers[at].Handle(t.Context(), tx, event)
	}); err != nil {
		t.Fatal(err)
	}
}

func TestFlowMain(t *testing.T) {
	t.Parallel()
	ctx, uow, live := t.Context(), db.New(testkit.DB(t)), &channel{}
	a := app.App{
		UoW: uow, Users: everyoneActive{}, Blocks: nobodyBlocked{}, Cabals: activeCabals{}, Members: oneCabal{},
		Proposals: noProposals{}, Trades: noTrades{}, Realtime: live,
		Limits: app.NewLimits(func() time.Time { return time.Unix(0, 0) }), Log: slog.New(slog.DiscardHandler),
	}
	insert := func(sql string, args ...any) (id uuid.UUID) {
		t.Helper()
		if err := uow.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	ana := insert(`INSERT INTO users (privy_user_id) VALUES ('ana') RETURNING id`)
	ben := insert(`INSERT INTO users (privy_user_id) VALUES ('ben') RETURNING id`)
	cabalID := insert(`INSERT INTO cabals
		(name, creator_id, join_code, join_mode, voter_mode, threshold, proposal_expiry_seconds)
		VALUES ('The pot', $1, 'AAAAAAAA', 'open', 'all', 'majority', 3600) RETURNING id`, ben)

	deliver(t, a, "social.feed", events.Envelope{ID: cabalID, Event: events.Event{
		Type: "cabal.created", Version: 1, Actor: events.ByUser(ben),
		Payload: json.RawMessage(`{"cabal_id":"` + cabalID.String() + `"}`),
	}})
	if err := a.Follow(ctx, ana, ben, "profile"); err != nil {
		t.Fatal(err)
	}
	page := domain.Page{From: domain.NewestFirst(), Limit: 20}
	posts := must[app.Feed](t)(a.ReadFeed(ctx, ana, true, page)).Posts
	if len(posts) != 1 {
		t.Fatalf("the Following feed holds %+v", posts)
	}
	draft := app.Draft{AuthorID: ana, ThreadID: posts[0].ID, Body: "nice"}
	comment := must[uuid.UUID](t)(a.CreateComment(ctx, draft))
	if err := a.ReactComment(ctx, ben, comment, "heart"); err != nil {
		t.Fatal(err)
	}
	thread := must[app.Thread](t)(a.ReadComments(ctx, ben, posts[0].ID, page)).Comments
	if len(thread) != 1 || *thread[0].Body != "nice" ||
		!slices.Equal(thread[0].Reactions, []app.Reaction{{Emoji: "heart", Count: 1, IsMine: true}}) {
		t.Fatalf("the thread reads %+v", thread)
	}

	must[uuid.UUID](t)(a.PostChatMessage(ctx, app.Draft{AuthorID: ben, ThreadID: cabalID, Body: "gm"}))
	posted := events.Envelope{Event: events.Event{Type: "chat.message_posted", Version: 1}}
	if err := uow.QueryRow(ctx, `SELECT payload FROM events WHERE type = $1`, posted.Type).
		Scan(&posted.Payload); err != nil {
		t.Fatal(err)
	}
	deliver(t, a, "social.realtime", posted)
	if !slices.Equal(live.sent, []string{"cabal:" + cabalID.String()}) {
		t.Fatalf("the message went live on %v", live.sent)
	}
}
