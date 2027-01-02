package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

type termsRequest struct {
	Name                  *string                 `json:"name"`
	JoinMode              *contract.JoinMode      `json:"join_mode"`
	VoterMode             *contract.VoterMode     `json:"voter_mode"`
	Threshold             *contract.VoteThreshold `json:"threshold"`
	ProposalExpirySeconds *int32                  `json:"proposal_expiry_seconds"`
	SlippageBps           *int32                  `json:"slippage_bps"`
	MaxTradeBps           *int32                  `json:"max_trade_bps"`
}

type cabalResponse struct {
	ID                    uuid.UUID              `json:"id"`
	Name                  string                 `json:"name"`
	PictureURL            *string                `json:"picture_url"`
	CreatorID             uuid.UUID              `json:"creator_id"`
	JoinCode              string                 `json:"join_code"`
	JoinMode              contract.JoinMode      `json:"join_mode"`
	VoterMode             contract.VoterMode     `json:"voter_mode"`
	Threshold             contract.VoteThreshold `json:"threshold"`
	ProposalExpirySeconds int32                  `json:"proposal_expiry_seconds"`
	SlippageBps           int32                  `json:"slippage_bps"`
	MaxTradeBps           int32                  `json:"max_trade_bps"`
	Status                contract.Status        `json:"status"`
}

type previewResponse struct {
	ID          uuid.UUID         `json:"id"`
	Name        string            `json:"name"`
	PictureURL  *string           `json:"picture_url"`
	JoinMode    contract.JoinMode `json:"join_mode"`
	MemberCount int64             `json:"member_count"`
}

type joinedResponse struct {
	CabalID uuid.UUID `json:"cabal_id"`
	Status  string    `json:"status"`
}

func (a API) Routes() map[string]http.Handler {
	return map[string]http.Handler{
		"GET /v1/join-codes/{code}":                               a.signedIn(a.previewJoinCode),
		"POST /v1/cabals":                                         a.once(a.createCabal),
		"PATCH /v1/cabals/{id}":                                   a.once(a.updateCabal),
		"PUT /v1/cabals/{id}/picture":                             a.onceOr(a.setPicture, domain.PictureInvalid()),
		"DELETE /v1/cabals/{id}/picture":                          a.once(a.removePicture),
		"POST /v1/cabals/{id}/invites":                            a.once(a.inviteMember),
		"POST /v1/cabals/{id}/access-requests/{user_id}/decision": a.once(a.decideAccess),
		"DELETE /v1/cabals/{id}/access-requests/{user_id}":        a.once(a.revokeAccess),
		"DELETE /v1/cabals/{id}/members/me":                       a.once(a.leaveCabal),
		"POST /v1/join-codes/{code}/join":                         a.once(a.joinCabal),
		"POST /v1/admin/cabals/{id}/pause":                        a.once(a.cabalOrder(a.App.PauseCabal)),
		"POST /v1/admin/cabals/{id}/resume":                       a.once(a.cabalOrder(a.App.ResumeCabal)),
		"POST /v1/admin/cabals/{id}/ban":                          a.once(a.cabalOrder(a.App.BanCabal)),
		"POST /v1/admin/pause":                                    a.once(a.globalOrder(a.App.PauseAll)),
		"POST /v1/admin/resume":                                   a.once(a.globalOrder(a.App.ResumeAll)),
	}
}

func (a API) createCabal(r *http.Request, userID uuid.UUID) (any, error) {
	var body termsRequest
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	terms, err := domain.NewTerms(domain.Edit(body))
	if err != nil {
		return nil, err
	}
	cabal, err := a.App.CreateCabal(r.Context(), userID, r.Header.Get(idem.Header), terms)
	return describe(cabal), err
}

func (a API) updateCabal(r *http.Request, userID uuid.UUID) (any, error) {
	cabalID, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	var body termsRequest
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	cabal, err := a.App.UpdateCabal(r.Context(), cabalID, userID, domain.Edit(body))
	return describe(cabal), err
}

func (a API) setPicture(r *http.Request, userID uuid.UUID) (any, error) {
	cabalID, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "read picture")
	}
	picture, err := domain.ParsePicture(body)
	if err != nil {
		return nil, err
	}
	cabal, err := a.App.SetCabalPicture(r.Context(), cabalID, userID, picture)
	return describe(cabal), err
}

func (a API) removePicture(r *http.Request, userID uuid.UUID) (any, error) {
	cabalID, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	cabal, err := a.App.RemoveCabalPicture(r.Context(), cabalID, userID)
	return describe(cabal), err
}

func (a API) inviteMember(r *http.Request, userID uuid.UUID) (any, error) {
	cabalID, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	var body struct {
		Handle string `json:"handle"`
	}
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	return nil, a.App.InviteMember(r.Context(), cabalID, userID, body.Handle)
}

func (a API) decideAccess(r *http.Request, userID uuid.UUID) (any, error) {
	access, err := accessOf(r, userID)
	if err != nil {
		return nil, err
	}
	var body struct {
		IsAccepted *bool `json:"is_accepted"`
	}
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	if body.IsAccepted == nil {
		return nil, errs.New(errs.InvalidInput, "is_accepted is required")
	}
	return nil, a.App.DecideAccess(r.Context(), access, *body.IsAccepted)
}

func (a API) revokeAccess(r *http.Request, userID uuid.UUID) (any, error) {
	access, err := accessOf(r, userID)
	if err != nil {
		return nil, err
	}
	return nil, a.App.RevokeAccess(r.Context(), access)
}

func (a API) leaveCabal(r *http.Request, userID uuid.UUID) (any, error) {
	cabalID, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	var body struct {
		SuccessorID uuid.UUID `json:"successor_id"`
	}
	if err := readJSON(r, &body); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return nil, a.App.LeaveCabal(r.Context(), cabalID, userID, body.SuccessorID)
}

func (a API) previewJoinCode(r *http.Request, userID uuid.UUID) (any, error) {
	preview, err := a.App.PreviewJoinCode(r.Context(), guesser(r, userID), r.PathValue("code"))
	return previewResponse{
		ID: preview.Cabal.ID, Name: preview.Cabal.Name, PictureURL: optional(preview.Cabal.PictureURL),
		JoinMode: preview.Cabal.Rules.JoinMode, MemberCount: preview.MemberCount,
	}, err
}

func (a API) joinCabal(r *http.Request, userID uuid.UUID) (any, error) {
	joined, err := a.App.JoinCabal(r.Context(), guesser(r, userID), r.PathValue("code"))
	reply := joinedResponse{CabalID: joined.CabalID, Status: "requested"}
	if joined.IsMember {
		reply.Status = "active"
	}
	return reply, err
}

type runOrder func(ctx context.Context, order app.AdminOrder) error

func (API) cabalOrder(run runOrder) action {
	return func(r *http.Request, adminID uuid.UUID) (any, error) {
		cabalID, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		return nil, runWithReason(r, run, app.AdminOrder{AdminID: adminID, CabalID: cabalID})
	}
}

func (API) globalOrder(run runOrder) action {
	return func(r *http.Request, adminID uuid.UUID) (any, error) {
		return nil, runWithReason(r, run, app.AdminOrder{AdminID: adminID})
	}
}

func runWithReason(r *http.Request, run runOrder, order app.AdminOrder) error {
	var body struct {
		Reason string `json:"reason"`
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	order.Reason = body.Reason
	return run(r.Context(), order)
}

func accessOf(r *http.Request, actorID uuid.UUID) (app.Access, error) {
	cabalID, err := pathID(r, "id")
	if err != nil {
		return app.Access{}, err
	}
	userID, err := pathID(r, "user_id")
	return app.Access{CabalID: cabalID, UserID: userID, ActorID: actorID}, err
}

func pathID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		return uuid.Nil, errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "read "+name)
	}
	return id, nil
}

func readJSON(r *http.Request, into any) error {
	if err := json.NewDecoder(r.Body).Decode(into); err != nil {
		return errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "read request body")
	}
	return nil
}

func describe(c contract.Cabal) cabalResponse {
	return cabalResponse{
		ID: c.ID, Name: c.Name, PictureURL: optional(c.PictureURL), CreatorID: c.CreatorID, JoinCode: c.JoinCode,
		JoinMode: c.Rules.JoinMode, VoterMode: c.Rules.VoterMode, Threshold: c.Rules.Threshold,
		ProposalExpirySeconds: c.Rules.ProposalExpirySeconds, SlippageBps: c.Rules.SlippageBps,
		MaxTradeBps: c.Rules.MaxTradeBps, Status: c.Status,
	}
}

func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
