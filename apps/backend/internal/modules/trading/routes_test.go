package trading_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger"
	ledgercontract "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

func TestTheRetryRouteSpeaksTheAPISpec(t *testing.T) {
	t.Parallel()
	ctx, uow := t.Context(), db.New(testkit.DB(t))
	insert := func(sql string, args ...any) (id uuid.UUID) {
		t.Helper()
		if err := uow.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	var at time.Time
	if err := uow.QueryRow(ctx, `SELECT now()`).Scan(&at); err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return at }
	ana := insert(`INSERT INTO users (privy_user_id) VALUES ('ana') RETURNING id`)
	pot := insert(`INSERT INTO cabals
		(name, creator_id, join_code, join_mode, voter_mode, threshold, proposal_expiry_seconds)
		VALUES ('pot', $1, 'ABCDEFGH', 'open', 'all', 'majority', 3600) RETURNING id`, ana)
	insert(`INSERT INTO cabal_members (cabal_id, user_id, status, joined_at)
		VALUES ($1, $2, 'active', now()) RETURNING user_id`, pot, ana)
	asset := insert(`INSERT INTO assets (symbol, mint, decimals, display_name, issuer_tradable)
		VALUES ('TSLAx', 'TSLAx', 8, 'Tesla', true) RETURNING id`)
	proposal := insert(`INSERT INTO proposals (cabal_id, proposer_id, side, asset_id, amount, quote_out_amount,
		quoted_at, threshold_votes, voter_count, slippage_bps, max_trade_bps, expires_at)
		VALUES ($1, $2, 'buy', $3, 10, 1, now(), 1, 1, 100, 10000, now()) RETURNING id`, pot, ana, asset)

	book := ledger.New(uow, nil, now)
	open := func(key string, status ledgercontract.OpStatus) (op ledgercontract.Op) {
		t.Helper()
		if err := uow.Do(ctx, func(tx *db.Tx) (err error) {
			op, _, err = book.Store.Open(ctx, tx, ledgercontract.OpenOp{
				Kind: ledgercontract.OpSwap, Status: status, RequestKey: key, CabalID: pot, ProposalID: proposal,
				Side: ledgercontract.Buy, Asset: "TSLAx", Amount: ledgercontract.NewAmount(10),
			})
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return op
	}
	failed := open("proposal:"+proposal.String(), ledgercontract.Failed)
	retried := open("retry:"+failed.ID.String(), ledgercontract.Created)

	routes := trading.New(app.App{
		UoW:     uow,
		Money:   app.Money{Store: book.Store, Reader: book.Reader},
		Members: cabal.New(cabal.Deps{UoW: uow, Now: now}).Members,
		People:  identity.New(identity.Deps{UoW: uow, Now: now}).Users,
		Log:     slog.New(slog.DiscardHandler),
		Now:     now,
	}, func(context.Context, string) (uuid.UUID, error) { return ana, nil }).Routes
	mux := http.NewServeMux()
	for pattern, handler := range routes {
		mux.Handle(pattern, handler)
	}
	for name, c := range map[string]struct {
		swap, token string
		status      int
		body        string
	}{
		"retried":   {failed.ID.String(), "ana", http.StatusAccepted, `{"id":"` + retried.ID.String() + `","status":"created"}`},
		"no token":  {failed.ID.String(), "", http.StatusUnauthorized, `{"code":"Unauthorized"}`},
		"not an id": {"nope", "ana", http.StatusNotFound, `{"code":"SwapNotFound"}`},
		"unknown":   {ana.String(), "ana", http.StatusNotFound, `{"code":"SwapNotFound"}`},
	} {
		r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/swaps/"+c.swap+"/retry", nil)
		r.Header.Set("Authorization", "Bearer "+c.token)
		r.Header.Set(idem.Header, uuid.NewSHA1(uuid.Nil, []byte(name)).String())
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, r)
		if body := strings.TrimSpace(recorder.Body.String()); recorder.Code != c.status || body != c.body {
			t.Errorf("%s: replied %d %s", name, recorder.Code, body)
		}
	}
}
