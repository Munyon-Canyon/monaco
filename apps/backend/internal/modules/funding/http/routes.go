package http

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/funding/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

const (
	maxJSONBytes    = 1 << 16
	maxWebhookBytes = 8 << 20
)

type API struct {
	App           app.App
	Authenticate  func(ctx context.Context, token string) (uuid.UUID, error)
	WebhookSecret string
	Idem          *idem.Store
	Log           *slog.Logger
}

type errorResponse struct {
	Code errs.Code `json:"code"`
}

type userHandler func(w http.ResponseWriter, r *http.Request, userID uuid.UUID)

func (a API) Routes() map[string]http.Handler {
	return map[string]http.Handler{
		"POST /v1/webhooks/solana":               http.HandlerFunc(a.receiveBalanceWebhook),
		"POST /v1/onramp/sessions":               a.signedIn(a.once(a.createOnrampSession)),
		"POST /v1/onramp/sessions/exchange":      http.HandlerFunc(a.exchangeOnrampToken),
		"PATCH /v1/onramp/sessions/{id}":         a.signedIn(a.reportOnrampStatus),
		"POST /v1/me/withdrawals/authorizations": a.signedIn(a.once(a.authorizeWithdrawal)),
		"POST /v1/me/withdrawals":                a.signedIn(a.once(a.withdraw)),
	}
}

func (a API) receiveBalanceWebhook(w http.ResponseWriter, r *http.Request) {
	if !a.isFromProvider(r) {
		a.fail(w, r, errs.New(errs.Unauthorized, "the webhook signature is wrong"))
		return
	}
	var reports []struct {
		AccountData []struct {
			Account             string `json:"account"`
			TokenBalanceChanges []struct {
				UserAccount string `json:"userAccount"`
			} `json:"tokenBalanceChanges"`
		} `json:"accountData"`
	}
	if err := readJSON(w, r, maxWebhookBytes, &reports); err != nil {
		a.fail(w, r, err)
		return
	}
	var addresses []string
	for _, report := range reports {
		for _, account := range report.AccountData {
			addresses = append(addresses, account.Account)
			for _, change := range account.TokenBalanceChanges {
				addresses = append(addresses, change.UserAccount)
			}
		}
	}
	a.replyEmpty(w, r, a.App.ReceiveBalanceWebhook(r.Context(), addresses))
}

func (a API) isFromProvider(r *http.Request) bool {
	got, want := sha256.Sum256([]byte(r.Header.Get("Authorization"))), sha256.Sum256([]byte(a.WebhookSecret))
	return a.WebhookSecret != "" && subtle.ConstantTimeCompare(got[:], want[:]) == 1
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

func clientKey(r *http.Request) (string, error) {
	key, err := uuid.Parse(r.Header.Get(idem.Header))
	if err != nil {
		return "", errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "read idempotency key")
	}
	return key.String(), nil
}

func (a API) fail(w http.ResponseWriter, r *http.Request, err error) {
	if _, isTooLarge := errors.AsType[*http.MaxBytesError](err); isTooLarge {
		err = errs.New(errs.InvalidInput, "the request body is too large")
	}
	status := errs.HTTPStatus(err)
	if status >= http.StatusInternalServerError {
		a.Log.ErrorContext(r.Context(), "request failed", slog.String("route", r.Pattern), slog.Any("error", err))
	}
	a.reply(w, r, status, errorResponse{Code: errs.CodeOf(err)})
}

func (a API) replyEmpty(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a API) reply(w http.ResponseWriter, r *http.Request, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		a.Log.WarnContext(r.Context(), "reply not sent", slog.Any("error", err))
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, maxBytes int64, into any) error {
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes)).Decode(into)
	return invalidInput(err, "read request body")
}

func invalidInput(err error, msg string) error {
	if err == nil {
		return nil
	}
	return errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, msg)
}

func rfc3339(at time.Time) string { return at.UTC().Format(time.RFC3339) }
