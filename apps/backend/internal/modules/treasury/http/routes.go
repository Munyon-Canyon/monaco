package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

type Authenticate func(ctx context.Context, token string) (uuid.UUID, error)

type API struct {
	App          app.App
	Authenticate Authenticate
	Idem         *idem.Store
	Log          *slog.Logger
}

type opResponse struct {
	ID     uuid.UUID       `json:"id"`
	Status ledger.OpStatus `json:"status"`
}

type errorResponse struct {
	Code errs.Code `json:"code"`
}

type caller struct{ userID, cabalID, key uuid.UUID }

func (a API) Routes() map[string]http.Handler {
	return map[string]http.Handler{
		"POST /v1/cabals/{id}/fund":     a.moneyRoute(a.fund),
		"POST /v1/cabals/{id}/cashouts": a.moneyRoute(a.cashOut),
	}
}

func (a API) fund(r *http.Request, who caller) (ledger.Op, error) {
	var body struct {
		Amount string `json:"amount"`
	}
	if err := readJSON(r, &body); err != nil {
		return ledger.Op{}, err
	}
	amount, err := domain.ParseFundAmount(body.Amount)
	if err != nil {
		return ledger.Op{}, err
	}
	return a.App.FundCabal(r.Context(), app.FundOrder{
		UserID: who.userID, CabalID: who.cabalID, ClientKey: who.key, Amount: amount,
	})
}

func (a API) cashOut(r *http.Request, who caller) (ledger.Op, error) {
	var body struct {
		Shares        string `json:"shares"`
		ExpectedValue string `json:"expected_value"`
	}
	if err := readJSON(r, &body); err != nil {
		return ledger.Op{}, err
	}
	shares, err := domain.ParseShares(body.Shares)
	if err != nil {
		return ledger.Op{}, err
	}
	expected, err := domain.ParseUSDC(body.ExpectedValue)
	if err != nil {
		return ledger.Op{}, err
	}
	return a.App.CashOut(r.Context(), app.CashOutOrder{
		UserID: who.userID, CabalID: who.cabalID, ClientKey: who.key, Shares: shares, ExpectedValue: expected,
	})
}

func (a API) moneyRoute(run func(r *http.Request, who caller) (ledger.Op, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, err := a.authenticate(r)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		once := idem.Middleware{
			Store: a.Idem, Log: a.Log, Fail: a.fail,
			User: func(*http.Request) (uuid.UUID, error) { return userID, nil },
		}
		once.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			who := caller{userID: userID}
			var err error
			if who.cabalID, err = uuid.Parse(r.PathValue("id")); err == nil {
				who.key, err = uuid.Parse(r.Header.Get(idem.Header))
			}
			if err != nil {
				a.fail(w, r, errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "read request ids"))
				return
			}
			op, err := run(r, who)
			if err != nil {
				a.fail(w, r, err)
				return
			}
			a.reply(w, r, http.StatusAccepted, opResponse{ID: op.ID, Status: op.Status})
		})).ServeHTTP(w, r)
	})
}

func (a API) authenticate(r *http.Request) (uuid.UUID, error) {
	token, err := auth.BearerToken(r)
	if err != nil {
		return uuid.Nil, err
	}
	return a.Authenticate(r.Context(), token)
}

func (a API) fail(w http.ResponseWriter, r *http.Request, err error) {
	status := errs.HTTPStatus(err)
	if status >= http.StatusInternalServerError {
		a.Log.ErrorContext(r.Context(), "request failed", slog.String("route", r.Pattern), slog.Any("error", err))
	}
	a.reply(w, r, status, errorResponse{Code: errs.CodeOf(err)})
}

func (a API) reply(w http.ResponseWriter, r *http.Request, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		a.Log.WarnContext(r.Context(), "reply not sent", slog.Any("error", err))
	}
}

func readJSON(r *http.Request, into any) error {
	if err := json.NewDecoder(r.Body).Decode(into); err != nil {
		return errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "read request body")
	}
	return nil
}
