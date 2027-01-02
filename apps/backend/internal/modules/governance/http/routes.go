package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/governance/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

const maxJSONBytes = 1 << 16

type Authenticate func(ctx context.Context, token string) (userID uuid.UUID, err error)

type API struct {
	App          app.App
	Authenticate Authenticate
	Idem         *idem.Store
	Log          *slog.Logger
}

type voteResponse struct {
	UserID      uuid.UUID       `json:"user_id"`
	Handle      *string         `json:"handle"`
	DisplayName string          `json:"display_name"`
	PhotoURL    *string         `json:"photo_url"`
	Choice      contract.Choice `json:"choice"`
}

type votesResponse struct {
	contract.Card
	Votes []voteResponse `json:"votes"`
}

type errorResponse struct {
	Code errs.Code `json:"code"`
}

type idHandler func(w http.ResponseWriter, r *http.Request, userID, pathID uuid.UUID)

func (a API) Routes() map[string]http.Handler {
	return map[string]http.Handler{
		"POST /v1/cabals/{id}/proposals":     a.signedIn(a.once(a.proposeTrade)),
		"POST /v1/proposals/{id}/votes":      a.signedIn(a.once(a.castVote)),
		"GET /v1/proposals/{id}/votes":       a.signedIn(a.listVotes),
		"DELETE /v1/proposals/{id}":          a.signedIn(a.withdrawProposal),
		"POST /v1/admin/proposals/{id}/void": a.signedIn(a.once(a.voidProposal)),
	}
}

func (a API) proposeTrade(w http.ResponseWriter, r *http.Request, userID, cabalID uuid.UUID) {
	var body struct {
		Side    contract.Side `json:"side"`
		AssetID uuid.UUID     `json:"asset_id"`
		Amount  int64         `json:"amount,string"`
	}
	if err := readJSON(w, r, &body); err != nil {
		a.fail(w, r, err)
		return
	}
	requestKey, err := uuid.Parse(r.Header.Get(idem.Header))
	if err != nil {
		a.fail(w, r, invalid(err, "read idempotency key"))
		return
	}
	proposal, err := a.App.ProposeTrade(r.Context(), app.Draft{
		RequestKey: requestKey, CabalID: cabalID, ProposerID: userID,
		Side: body.Side, AssetID: body.AssetID, Amount: body.Amount,
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.reply(w, r, http.StatusCreated, proposal)
}

func (a API) castVote(w http.ResponseWriter, r *http.Request, userID, proposalID uuid.UUID) {
	var body struct {
		Choice contract.Choice `json:"choice"`
	}
	if err := readJSON(w, r, &body); err != nil {
		a.fail(w, r, err)
		return
	}
	votes, err := a.App.CastVote(r.Context(), proposalID, userID, body.Choice)
	a.replyVotes(w, r, votes, err)
}

func (a API) listVotes(w http.ResponseWriter, r *http.Request, userID, proposalID uuid.UUID) {
	votes, err := a.App.ListVotes(r.Context(), proposalID, userID)
	a.replyVotes(w, r, votes, err)
}

func (a API) withdrawProposal(w http.ResponseWriter, r *http.Request, userID, proposalID uuid.UUID) {
	if err := a.App.WithdrawProposal(r.Context(), proposalID, userID); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a API) voidProposal(w http.ResponseWriter, r *http.Request, adminID, proposalID uuid.UUID) {
	var body struct {
		Reason string `json:"reason"`
	}
	if err := readJSON(w, r, &body); err != nil {
		a.fail(w, r, err)
		return
	}
	if err := a.App.VoidProposal(r.Context(), app.VoidOrder{
		AdminID: adminID, ProposalID: proposalID, Reason: body.Reason,
	}); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a API) signedIn(next idHandler) http.Handler {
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
		pathID, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			a.fail(w, r, invalid(err, "read the id in the path"))
			return
		}
		next(w, r, userID, pathID)
	})
}

func (a API) once(next idHandler) idHandler {
	return func(w http.ResponseWriter, r *http.Request, userID, pathID uuid.UUID) {
		idem.Middleware{
			Store: a.Idem,
			Log:   a.Log,
			User:  func(*http.Request) (uuid.UUID, error) { return userID, nil },
			Fail:  a.fail,
		}.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next(w, r, userID, pathID)
		})).ServeHTTP(w, r)
	}
}

func (a API) replyVotes(w http.ResponseWriter, r *http.Request, votes app.Votes, err error) {
	if err != nil {
		a.fail(w, r, err)
		return
	}
	response := votesResponse{Card: votes.Card}
	for _, vote := range votes.Names {
		response.Votes = append(response.Votes, voteResponse{
			UserID: vote.UserID, Handle: optional(vote.Handle), DisplayName: vote.DisplayName,
			PhotoURL: optional(vote.PhotoURL), Choice: vote.Choice,
		})
	}
	a.reply(w, r, http.StatusOK, response)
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
		return invalid(err, "read request body")
	}
	return nil
}

func invalid(err error, msg string) error {
	return errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, msg)
}

func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
