package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/social/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

const maxJSONBytes = 1 << 16

type API struct {
	App          app.App
	Authenticate func(ctx context.Context, token string) (uuid.UUID, error)
	Idem         *idem.Store
	Log          *slog.Logger
}

type errorResponse struct {
	Code errs.Code `json:"code"`
}

type createdResponse struct {
	ID uuid.UUID `json:"id"`
}

type endpoint func(r *http.Request, userID uuid.UUID) (body any, err error)

func (a API) signedIn(run endpoint) http.Handler { return a.authenticated(a.serve(run)) }

func (a API) once(run endpoint) http.Handler {
	return a.authenticated(func(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
		idem.Middleware{
			Store: a.Idem,
			Log:   a.Log,
			User:  func(*http.Request) (uuid.UUID, error) { return userID, nil },
			Fail:  a.fail,
		}.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			a.serve(run)(w, r, userID)
		})).ServeHTTP(w, r)
	})
}

func (a API) authenticated(next func(http.ResponseWriter, *http.Request, uuid.UUID)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, err := auth.BearerToken(r)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		userID, err := a.Authenticate(r.Context(), token)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxJSONBytes)
		next(w, r, userID)
	})
}

func (a API) serve(run endpoint) func(http.ResponseWriter, *http.Request, uuid.UUID) {
	return func(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
		body, err := run(r, userID)
		switch {
		case err != nil:
			a.fail(w, r, err)
		case body == nil:
			w.WriteHeader(http.StatusNoContent)
		default:
			a.reply(w, r, http.StatusOK, body)
		}
	}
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
	err := json.NewDecoder(r.Body).Decode(into)
	if err != nil && !errors.Is(err, io.EOF) {
		return errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "read request body")
	}
	return nil
}

func pathID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		return uuid.Nil, errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "read "+name)
	}
	return id, nil
}
