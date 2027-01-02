package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/app"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

type API struct {
	App      app.App
	Sessions identity.Sessions
	Idem     *idem.Store
	Log      *slog.Logger
}

type errorResponse struct {
	Code errs.Code `json:"code"`
}

type action func(r *http.Request, userID uuid.UUID) (reply any, err error)

func (a API) signedIn(run action) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, err := a.authenticate(r)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		a.run(w, r, userID, run)
	})
}

func (a API) once(run action) http.Handler {
	return a.onceOr(run, errs.New(errs.InvalidInput, "the request body is too large"))
}

func (a API) onceOr(run action, tooLarge error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, err := a.authenticate(r)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		idem.Middleware{
			Store: a.Idem,
			Log:   a.Log,
			User:  func(*http.Request) (uuid.UUID, error) { return userID, nil },
			Fail: func(w http.ResponseWriter, r *http.Request, err error) {
				if _, isTooLarge := errors.AsType[*http.MaxBytesError](err); isTooLarge {
					err = tooLarge
				}
				a.fail(w, r, err)
			},
		}.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			a.run(w, r, userID, run)
		})).ServeHTTP(w, r)
	})
}

func (a API) authenticate(r *http.Request) (uuid.UUID, error) {
	token, err := auth.BearerToken(r)
	if err != nil {
		return uuid.Nil, err
	}
	return a.Sessions.Authenticate(r.Context(), token)
}

func (a API) run(w http.ResponseWriter, r *http.Request, userID uuid.UUID, run action) {
	reply, err := run(r, userID)
	switch {
	case err != nil:
		a.fail(w, r, err)
	case reply == nil:
		w.WriteHeader(http.StatusNoContent)
	default:
		a.reply(w, r, http.StatusOK, reply)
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

func guesser(r *http.Request, userID uuid.UUID) app.Guesser {
	hops := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	address := strings.TrimSpace(hops[len(hops)-1])
	if address == "" {
		address, _, _ = net.SplitHostPort(r.RemoteAddr)
	}
	return app.Guesser{UserID: userID, Address: address}
}
