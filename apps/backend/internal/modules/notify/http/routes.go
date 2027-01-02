package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/notify/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/notify/domain"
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

type userHandler func(w http.ResponseWriter, r *http.Request, userID uuid.UUID)

func (a API) Routes() map[string]http.Handler {
	return map[string]http.Handler{
		"POST /v1/devices":                    a.signedIn(a.once(a.registerDevice)),
		"DELETE /v1/devices/{token}":          a.signedIn(a.removeDevice),
		"GET /v1/me/notification-preferences": a.signedIn(a.preferences),
		"PUT /v1/me/notification-preferences": a.signedIn(a.setPreferences),
	}
}

func (a API) registerDevice(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	var body struct {
		Token       string `json:"token"`
		Environment string `json:"environment"`
	}
	if err := readJSON(w, r, &body); err != nil {
		a.fail(w, r, err)
		return
	}
	token, err := domain.ParseDeviceToken(body.Token)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	environment, err := domain.ParseEnvironment(body.Environment)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.replyDone(w, r, a.App.RegisterDevice(r.Context(), userID, token, environment))
}

func (a API) removeDevice(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	token, err := domain.ParseDeviceToken(r.PathValue("token"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.replyDone(w, r, a.App.RemoveDevice(r.Context(), userID, token))
}

func (a API) preferences(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	switches, err := a.App.NotificationPreferences(r.Context(), userID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.reply(w, r, http.StatusOK, switches)
}

func (a API) setPreferences(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	var body map[string]*bool
	if err := readJSON(w, r, &body); err != nil {
		a.fail(w, r, err)
		return
	}
	switches, err := domain.ParseSwitches(body)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.replyDone(w, r, a.App.SetNotificationPreferences(r.Context(), userID, switches))
}

func (a API) signedIn(next userHandler) http.Handler {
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
		next(w, r, userID)
	})
}

func (a API) once(next userHandler) userHandler {
	return func(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
		idem.Middleware{
			Store: a.Idem,
			Log:   a.Log,
			User:  func(*http.Request) (uuid.UUID, error) { return userID, nil },
			Fail:  a.fail,
		}.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next(w, r, userID)
		})).ServeHTTP(w, r)
	}
}

func (a API) replyDone(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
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

func readJSON(w http.ResponseWriter, r *http.Request, into any) error {
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBytes)).Decode(into)
	if err != nil {
		return errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "read request body")
	}
	return nil
}
