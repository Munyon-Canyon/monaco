package http

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/funding/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/domain"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
)

type onrampSessionResponse struct {
	ID        uuid.UUID `json:"id"`
	LinkToken string    `json:"link_token"`
	ExpiresAt string    `json:"expires_at"`
}

type openedOnrampResponse struct {
	ID            uuid.UUID `json:"id"`
	WalletAddress string    `json:"wallet_address"`
}

func (a API) createOnrampSession(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	key, err := clientKey(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	session, err := a.App.CreateOnrampSession(r.Context(), userID, key)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.reply(w, r, http.StatusCreated, onrampSessionResponse{
		ID: session.ID, LinkToken: session.LinkToken, ExpiresAt: rfc3339(session.ExpiresAt),
	})
}

func (a API) exchangeOnrampToken(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LinkToken string `json:"link_token"`
	}
	if err := readJSON(w, r, maxJSONBytes, &body); err != nil {
		a.fail(w, r, err)
		return
	}
	opened, err := a.App.ExchangeOnrampToken(r.Context(), body.LinkToken)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.reply(w, r, http.StatusOK, openedOnrampResponse(opened))
}

func (a API) reportOnrampStatus(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	sessionID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.fail(w, r, invalidInput(err, "read session id"))
		return
	}
	var body struct {
		Status         string `json:"status"`
		PrivySessionID string `json:"privy_session_id"`
	}
	if err := readJSON(w, r, maxJSONBytes, &body); err != nil {
		a.fail(w, r, err)
		return
	}
	status, err := domain.ParseReportedOnrampStatus(body.Status)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.replyEmpty(w, r, a.App.ReportOnrampStatus(r.Context(), app.OnrampReport{
		UserID: userID, SessionID: sessionID, Status: ledger.OpStatus(status), PrivySessionID: body.PrivySessionID,
	}))
}
