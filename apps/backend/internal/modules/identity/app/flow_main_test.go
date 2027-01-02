package app_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity/domain"
	treasury "github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth/authtest"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

type noHoldings struct{}

func (noHoldings) LockUser(context.Context, *db.Tx, uuid.UUID) error { return nil }

func (noHoldings) Holding(context.Context, *db.Tx, uuid.UUID) (treasury.Holding, error) {
	return treasury.Holding{}, nil
}

type photoURLs struct{}

func (photoURLs) Put(context.Context, string, string, []byte) error { return nil }

func (photoURLs) URL(key string) string { return key }

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestFlowMain(t *testing.T) {
	t.Parallel()
	ctx, uow, privy := t.Context(), db.New(testkit.DB(t)), authtest.NewPrivy()
	a := app.App{
		UoW:      uow,
		Privy:    privy,
		Balances: noHoldings{},
		Photos:   photoURLs{},
		Uploads:  app.NewUploadLimit(func() time.Time { return time.Unix(0, 0) }),
	}
	token := privy.SignUp("ana", auth.Email)
	me, err := a.SignIn(ctx, token)
	must(t, err)
	_, err = a.SetHandle(ctx, me.ID, "ana")
	must(t, err)
	_, err = a.UpdateProfile(ctx, me.ID, "Ana")
	must(t, err)
	photo := domain.Photo{Body: []byte("photo"), ContentType: "image/png"}
	_, err = a.UploadProfilePhoto(ctx, me.ID, photo)
	must(t, err)

	got, err := a.SignIn(ctx, token)
	must(t, err)
	want := app.Me{
		ID: me.ID, Handle: "ana", DisplayName: "Ana", PhotoURL: photo.Key(me.ID), WalletAddress: "address-1",
	}
	if got != want {
		t.Fatalf("read back %+v, want %+v", got, want)
	}
	must(t, a.DeleteAccount(ctx, me.ID))

	var types []string
	var isAboutAna bool
	must(t, uow.QueryRow(ctx, `SELECT array_agg(type ORDER BY occurred_at),
		bool_and(subject = $1::text AND actor_id::text = $1 AND payload ->> 'user_id' = $1) FROM events`,
		me.ID.String()).Scan(&types, &isAboutAna))
	wantTypes := []string{
		"user.created", "user.profile_updated", "user.profile_updated", "user.profile_updated", "user.deleted",
	}
	if !slices.Equal(types, wantTypes) || !isAboutAna {
		t.Fatalf("outbox holds %v, all about the person: %v", types, isAboutAna)
	}
}
