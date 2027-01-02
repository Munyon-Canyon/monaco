package http

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/funding/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/domain"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
)

type authorizationResponse struct {
	ID        uuid.UUID `json:"authorization_id"`
	ExpiresAt string    `json:"expires_at"`
}

type withdrawalResponse struct {
	ID      uuid.UUID `json:"id"`
	Status  string    `json:"status"`
	Amount  string    `json:"amount"`
	Address string    `json:"address"`
	Failure *string   `json:"failure"`
}

type withdrawalBody struct {
	Amount          string    `json:"amount"`
	Address         string    `json:"address"`
	AuthorizationID uuid.UUID `json:"authorization_id"`
}

func (a API) authorizeWithdrawal(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	want, _, err := readWithdrawal(w, r, userID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	token, err := auth.BearerToken(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	authorization, err := a.App.AuthorizeWithdrawal(r.Context(), want, issuedAt(token))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.reply(w, r, http.StatusCreated, authorizationResponse{
		ID: authorization.ID, ExpiresAt: rfc3339(authorization.Until),
	})
}

func (a API) withdraw(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	want, authorizationID, err := readWithdrawal(w, r, userID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	got, err := a.App.Withdraw(r.Context(), want, authorizationID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	response := withdrawalResponse{
		ID: got.ID, Status: string(got.Status), Amount: domain.FormatUSDC(got.Amount.Big()), Address: got.Address,
	}
	if got.Failure != "" {
		failure := string(got.Failure)
		response.Failure = &failure
	}
	a.reply(w, r, http.StatusOK, response)
}

func readWithdrawal(
	w http.ResponseWriter, r *http.Request, userID uuid.UUID,
) (app.WithdrawalRequest, uuid.UUID, error) {
	var body withdrawalBody
	if err := readJSON(w, r, maxJSONBytes, &body); err != nil {
		return app.WithdrawalRequest{}, uuid.Nil, err
	}
	key, err := clientKey(r)
	if err != nil {
		return app.WithdrawalRequest{}, uuid.Nil, err
	}
	amount, err := domain.ParseUSDC(body.Amount)
	if err != nil {
		return app.WithdrawalRequest{}, uuid.Nil, err
	}
	address, err := domain.ParseAddress(body.Address)
	if err != nil {
		return app.WithdrawalRequest{}, uuid.Nil, err
	}
	return app.WithdrawalRequest{
		UserID: userID, ClientKey: key, Amount: ledger.AmountFromBig(amount), Address: address,
	}, body.AuthorizationID, nil
}

func issuedAt(verifiedToken string) time.Time {
	parts := strings.Split(verifiedToken, ".")
	if len(parts) != 3 {
		return time.Time{}
	}
	var claims struct {
		IssuedAt int64 `json:"iat"`
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(payload, &claims) != nil {
		return time.Time{}
	}
	return time.Unix(claims.IssuedAt, 0)
}
