package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/ops/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/ops/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

type API struct {
	App          app.App
	Authenticate func(ctx context.Context, token string) (uuid.UUID, error)
	Idem         *idem.Store
	Log          *slog.Logger
}

type errorResponse struct {
	Code errs.Code `json:"code"`
}

func (a API) Routes() map[string]http.Handler {
	return map[string]http.Handler{
		"GET /v1/app/config":                       http.HandlerFunc(a.getConfig),
		"POST /v1/admin/dead-letters/{id}/redrive": a.order(a.App.RedriveDeadLetter),
		"POST /v1/admin/dead-letters/{id}/discard": a.order(a.App.DiscardDeadLetter),
	}
}

func (a API) getConfig(w http.ResponseWriter, r *http.Request) {
	config, err := a.App.GetConfig(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.reply(w, r, http.StatusOK, config)
}

func (a API) order(run func(ctx context.Context, order app.DeadLetterOrder) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, err := auth.BearerToken(r)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		adminID, err := a.Authenticate(r.Context(), token)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		idem.Middleware{
			Store: a.Idem,
			Log:   a.Log,
			User:  func(*http.Request) (uuid.UUID, error) { return adminID, nil },
			Fail:  a.fail,
		}.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := runOrder(r, adminID, run); err != nil {
				a.fail(w, r, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})).ServeHTTP(w, r)
	})
}

func runOrder(
	r *http.Request, adminID uuid.UUID, run func(ctx context.Context, order app.DeadLetterOrder) error,
) error {
	var body struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "read request body")
	}
	id, err := domain.ParseDeadLetterID(r.PathValue("id"))
	if err != nil {
		return err
	}
	return run(r.Context(), app.DeadLetterOrder{AdminID: adminID, ID: id, Reason: body.Reason})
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
