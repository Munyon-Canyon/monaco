package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Sessions interface {
	Authenticate(ctx context.Context, token string) (uuid.UUID, error)
}

type API struct {
	Boards   app.Boards
	Sessions Sessions
	Log      *slog.Logger
}

type score struct {
	Rank      int64  `json:"rank"`
	Value     string `json:"value"`
	Gain      string `json:"gain"`
	ReturnBps *int64 `json:"return_bps"`
}

type cabal struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	PictureURL *string   `json:"picture_url"`
}

type person struct {
	ID          uuid.UUID `json:"id"`
	Handle      *string   `json:"handle"`
	DisplayName string    `json:"display_name"`
	PhotoURL    *string   `json:"photo_url"`
}

type cabalRow struct {
	score
	Cabal cabal `json:"cabal"`
}

type personRow struct {
	score
	Person person `json:"person"`
}

type boardResponse[Row any] struct {
	Rows       []Row   `json:"rows"`
	NextCursor *string `json:"next_cursor"`
}

type errorResponse struct {
	Code errs.Code `json:"code"`
}

type boardReader func(r *http.Request, viewer uuid.UUID, page domain.Page) (any, error)

func (a API) Routes() map[string]http.Handler {
	return map[string]http.Handler{
		"GET /v1/leaderboards/cabals":     a.board(a.cabals),
		"GET /v1/leaderboards/people":     a.board(a.people),
		"GET /v1/cabals/{id}/leaderboard": a.board(a.members),
	}
}

func (a API) board(read boardReader) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := a.read(r, read)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		a.reply(w, r, http.StatusOK, body)
	})
}

func (a API) read(r *http.Request, read boardReader) (any, error) {
	token, err := auth.BearerToken(r)
	if err != nil {
		return nil, err
	}
	viewer, err := a.Sessions.Authenticate(r.Context(), token)
	if err != nil {
		return nil, errs.Wrap(err, "authenticate")
	}
	query := r.URL.Query()
	page, err := domain.ParsePage(query.Get("range"), query.Get("cursor"), query.Get("limit"))
	if err != nil {
		return nil, err
	}
	return read(r, viewer, page)
}

func (a API) cabals(r *http.Request, _ uuid.UUID, page domain.Page) (any, error) {
	board, err := a.Boards.ReadCabalBoard(r.Context(), page)
	return toResponse(board, func(row app.CabalRow) cabalRow {
		return cabalRow{toScore(row.Score), cabal{
			ID: row.SubjectID, Name: row.Cabal.Name, PictureURL: optional(row.Cabal.PictureURL),
		}}
	}), err
}

func (a API) people(r *http.Request, viewer uuid.UUID, page domain.Page) (any, error) {
	filter := r.URL.Query().Get("filter")
	if filter != "" && filter != "friends" {
		return nil, errs.New(errs.InvalidInput, "the only filter is friends")
	}
	board, err := a.Boards.ReadPeopleBoard(r.Context(), viewer, page, filter == "friends")
	return toResponse(board, toPersonRow), err
}

func (a API) members(r *http.Request, viewer uuid.UUID, page domain.Page) (any, error) {
	cabalID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return nil, errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "read cabal id")
	}
	board, err := a.Boards.ReadMembersBoard(r.Context(), viewer, cabalID, page)
	return toResponse(board, toPersonRow), err
}

func toResponse[From, To any](board app.Board[From], convert func(From) To) boardResponse[To] {
	response := boardResponse[To]{Rows: make([]To, 0, len(board.Rows)), NextCursor: optional(board.Next)}
	for _, row := range board.Rows {
		response.Rows = append(response.Rows, convert(row))
	}
	return response
}

func toPersonRow(row app.PersonRow) personRow {
	return personRow{toScore(row.Score), person{
		ID: row.SubjectID, Handle: optional(row.Person.Handle), DisplayName: row.Person.DisplayName,
		PhotoURL: optional(row.Person.PhotoURL),
	}}
}

func toScore(s app.Score) score {
	return score{Rank: s.Rank, Value: s.Value.String(), Gain: s.Gain.String(), ReturnBps: s.ReturnBps}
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

func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
