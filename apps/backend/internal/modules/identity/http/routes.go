package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

const maxJSONBytes = 1 << 16

type API struct {
	App  app.App
	Idem *idem.Store
	Log  *slog.Logger
}

type meResponse struct {
	ID            uuid.UUID `json:"id"`
	Handle        *string   `json:"handle"`
	DisplayName   string    `json:"display_name"`
	PhotoURL      *string   `json:"photo_url"`
	WalletAddress string    `json:"wallet_address"`
}

type errorResponse struct {
	Code errs.Code `json:"code"`
}

type userHandler func(w http.ResponseWriter, r *http.Request, userID uuid.UUID)

func (a API) Routes() map[string]http.Handler {
	return map[string]http.Handler{
		"POST /v1/auth/sign-in":           http.HandlerFunc(a.signIn),
		"PUT /v1/me/handle":               a.signedIn(a.setHandle),
		"PATCH /v1/me":                    a.signedIn(a.updateProfile),
		"POST /v1/me/profile-photo":       a.signedIn(a.once(a.uploadPhoto, domain.PhotoInvalid())),
		"POST /v1/admin/users/{id}/ban":   a.signedIn(a.once(a.adminOrder(a.App.BanUser), bodyTooLarge())),
		"POST /v1/admin/users/{id}/unban": a.signedIn(a.once(a.adminOrder(a.App.UnbanUser), bodyTooLarge())),
		"DELETE /v1/me":                   http.HandlerFunc(a.deleteAccount),
	}
}

func (a API) signIn(w http.ResponseWriter, r *http.Request) {
	token, err := auth.BearerToken(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	me, err := a.App.SignIn(r.Context(), token)
	a.replyMe(w, r, me, err)
}

func (a API) setHandle(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	var body struct {
		Handle string `json:"handle"`
	}
	if err := readJSON(w, r, &body); err != nil {
		a.fail(w, r, err)
		return
	}
	handle, err := domain.ParseHandle(body.Handle)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	me, err := a.App.SetHandle(r.Context(), userID, handle)
	a.replyMe(w, r, me, err)
}

func (a API) updateProfile(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	var body struct {
		DisplayName string `json:"display_name"`
	}
	if err := readJSON(w, r, &body); err != nil {
		a.fail(w, r, err)
		return
	}
	name, err := domain.ParseDisplayName(body.DisplayName)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	me, err := a.App.UpdateProfile(r.Context(), userID, name)
	a.replyMe(w, r, me, err)
}

func (a API) uploadPhoto(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		a.fail(w, r, errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "read photo"))
		return
	}
	photo, err := domain.ParsePhoto(body)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	me, err := a.App.UploadProfilePhoto(r.Context(), userID, photo)
	a.replyMe(w, r, me, err)
}

func (a API) deleteAccount(w http.ResponseWriter, r *http.Request) {
	userID, err := a.authenticate(r)
	if err == nil {
		err = a.App.DeleteAccount(r.Context(), userID)
	}
	if err != nil && errs.CodeOf(err) != contract.AccountDeleted {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a API) adminOrder(run func(ctx context.Context, order app.AdminOrder) error) userHandler {
	return func(w http.ResponseWriter, r *http.Request, adminID uuid.UUID) {
		var body struct {
			Reason string `json:"reason"`
		}
		if err := readJSON(w, r, &body); err != nil {
			a.fail(w, r, err)
			return
		}
		userID, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			a.fail(w, r, errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "read user id"))
			return
		}
		if err := run(r.Context(), app.AdminOrder{AdminID: adminID, UserID: userID, Reason: body.Reason}); err != nil {
			a.fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func bodyTooLarge() error {
	return errs.New(errs.InvalidInput, "the request body is too large")
}

func (a API) authenticate(r *http.Request) (uuid.UUID, error) {
	token, err := auth.BearerToken(r)
	if err != nil {
		return uuid.Nil, err
	}
	return a.App.Authenticate(r.Context(), token)
}

func (a API) signedIn(next userHandler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, err := a.authenticate(r)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		next(w, r, userID)
	})
}

func (a API) once(next userHandler, tooLarge error) userHandler {
	return func(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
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
			next(w, r, userID)
		})).ServeHTTP(w, r)
	}
}

func (a API) replyMe(w http.ResponseWriter, r *http.Request, me app.Me, err error) {
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.reply(w, r, http.StatusOK, meResponse{
		ID: me.ID, Handle: optional(me.Handle), DisplayName: me.DisplayName,
		PhotoURL: optional(me.PhotoURL), WalletAddress: me.WalletAddress,
	})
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

func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
