package ranking_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

const (
	ana = "00000000-0000-4000-8000-00000000000a"
	ben = "00000000-0000-4000-8000-00000000000b"
	pot = "00000000-0000-4000-8000-0000000000c0"
)

func TestFlow43EveryOutcomeIsTheReplyTheFlowNames(t *testing.T) {
	t.Parallel()
	flow, err := os.ReadFile("../../../../../packages/flows/backend/43.tsv")
	if err != nil || !strings.Contains(string(flow), "\tok;InvalidInput;Unauthorized;CabalNotFound\t") {
		t.Fatalf("the outcomes of flow 43 changed: %s, %v", flow, err)
	}
	mux := http.NewServeMux()
	for pattern, handler := range ranking.New(ranking.Deps{
		UoW: db.New(testkit.DB(t)), Authenticate: authenticate, Census: stubs{}, Cabals: stubs{}, Members: stubs{}, People: stubs{},
		Blocks: stubs{}, Follows: stubs{}, Log: slog.New(slog.DiscardHandler),
	}).Routes {
		mux.Handle(pattern, handler)
	}
	const (
		cabals, people, members = "/v1/leaderboards/cabals", "/v1/leaderboards/people", "/v1/cabals/" + pot + "/leaderboard"

		empty     = `{"rows":[],"next_cursor":null}`
		invalid   = `{"code":"InvalidInput"}`
		signedOut = `{"code":"Unauthorized"}`
		notFound  = `{"code":"CabalNotFound"}`
		noMoneyIn = `{"rows":[{"rank":1,"value":"0","gain":"0","return_bps":null,"person":{"id":"` + ana +
			`","handle":"ana","display_name":"Ana","photo_url":null}}],"next_cursor":null}`
	)
	for _, c := range []struct {
		viewer, path string
		status       int
		body         string
	}{
		{ana, cabals + "?range=1H", http.StatusOK, empty},
		{ana, people + "?range=1M&filter=friends", http.StatusOK, empty},
		{ana, members + "?range=ALL&limit=1", http.StatusOK, noMoneyIn},
		{"", cabals + "?range=1D", http.StatusUnauthorized, signedOut},
		{"", people + "?range=1D", http.StatusUnauthorized, signedOut},
		{"", members + "?range=1D", http.StatusUnauthorized, signedOut},
		{"stranger", people + "?range=1D", http.StatusUnauthorized, signedOut},
		{ana, cabals, http.StatusBadRequest, invalid},
		{ana, people + "?range=1Y", http.StatusBadRequest, invalid},
		{ana, people + "?range=1D&filter=enemies", http.StatusBadRequest, invalid},
		{ana, cabals + "?range=1D&cursor=-1", http.StatusBadRequest, invalid},
		{ana, cabals + "?range=1D&cursor=abc", http.StatusBadRequest, invalid},
		{ana, cabals + "?range=1D&limit=0", http.StatusBadRequest, invalid},
		{ana, cabals + "?range=1D&limit=101", http.StatusBadRequest, invalid},
		{ana, "/v1/cabals/mine/leaderboard?range=1D", http.StatusBadRequest, invalid},
		{ben, members + "?range=1D", http.StatusNotFound, notFound},
	} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, c.path, nil)
		if c.viewer != "" {
			r.Header.Set("Authorization", "Bearer "+c.viewer)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if got := strings.TrimSpace(w.Body.String()); w.Code != c.status || got != c.body {
			t.Errorf("%q on %s replied %d %s, want %d %s", c.viewer, c.path, w.Code, got, c.status, c.body)
		}
	}
}

type (
	cabalCensus  = cabal.Census
	cabalReader  = cabal.Cabals
	memberReader = cabal.Members
	peopleReader = identity.Users
	blockReader  = identity.Blocks
)

type stubs struct {
	cabalCensus
	cabalReader
	memberReader
	peopleReader
	blockReader
}

func authenticate(_ context.Context, token string) (uuid.UUID, error) {
	id, err := uuid.Parse(token)
	if err != nil {
		return uuid.Nil, errs.New(errs.Unauthorized, "bad token")
	}
	return id, nil
}

func (stubs) Banned(context.Context, db.Querier) ([]uuid.UUID, error) { return nil, nil }

func (stubs) Cabals(context.Context, db.Querier, []uuid.UUID) (map[uuid.UUID]cabal.Cabal, error) {
	return map[uuid.UUID]cabal.Cabal{}, nil
}

func (stubs) IsMember(_ context.Context, _ db.Querier, _, userID uuid.UUID) (bool, error) {
	return userID.String() == ana, nil
}

func (stubs) Members(context.Context, db.Querier, uuid.UUID) ([]cabal.Member, error) {
	return []cabal.Member{{UserID: uuid.MustParse(ana)}}, nil
}

func (stubs) Profiles(context.Context, db.Querier, []uuid.UUID) (map[uuid.UUID]identity.Profile, error) {
	return map[uuid.UUID]identity.Profile{uuid.MustParse(ana): {Handle: "ana", DisplayName: "Ana"}}, nil
}

func (stubs) Unlisted(context.Context, db.Querier) ([]uuid.UUID, error) { return nil, nil }

func (stubs) BlockedEither(context.Context, db.Querier, uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}

func (stubs) Following(context.Context, db.Querier, uuid.UUID) ([]uuid.UUID, error) { return nil, nil }
