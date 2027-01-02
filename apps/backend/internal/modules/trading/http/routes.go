package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/trading/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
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

type swapResponse struct {
	ID     uuid.UUID `json:"id"`
	Status string    `json:"status"`
}

type errorResponse struct {
	Code errs.Code `json:"code"`
}

func (a API) Routes() map[string]http.Handler {
	return map[string]http.Handler{"POST /v1/swaps/{id}/retry": http.HandlerFunc(a.retry)}
}

func (a API) retry(w http.ResponseWriter, r *http.Request) {
	userID, err := a.authenticate(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	idem.Middleware{
		Store: a.Idem,
		Log:   a.Log,
		User:  func(*http.Request) (uuid.UUID, error) { return userID, nil },
		Fail:  a.fail,
	}.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		swapID, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			a.fail(w, r, errs.WrapCode(err, errs.NotFound, contract.SwapNotFound, "read swap id"))
			return
		}
		swap, err := a.App.RetryTrade(r.Context(), userID, swapID)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		a.reply(w, r, http.StatusAccepted, swapResponse{ID: swap.ID, Status: string(swap.Status)})
	})).ServeHTTP(w, r)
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
