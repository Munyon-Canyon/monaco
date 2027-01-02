package app

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type NewReport struct {
	ReporterID uuid.UUID
	Target     domain.ReportTarget
	Reason     domain.ReportReason
	Note       domain.Note
}

func (a App) CreateReport(ctx context.Context, report NewReport) error {
	if err := a.Limits.reports.take(report.ReporterID); err != nil {
		return err
	}
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := a.requireReportable(ctx, tx, report.ReporterID, report.Target); err != nil {
			return err
		}
		row := store.InsertReportParams{
			ReporterID: report.ReporterID, Reason: store.ReportReason(report.Reason),
			Note: pgtype.Text{String: string(report.Note), Valid: report.Note != ""},
		}
		switch report.Target.Type {
		case domain.ReportComment:
			row.CommentID = orNull(report.Target.ID)
		case domain.ReportUser:
			row.UserID = orNull(report.Target.ID)
		case domain.ReportCabal:
			row.CabalID = orNull(report.Target.ID)
		}
		id, err := store.New(tx).InsertReport(ctx, row)
		if err != nil {
			return errs.Wrap(err, "insert report")
		}
		return emit(ctx, tx, id, events.ByUser(report.ReporterID), contract.ReportCreated{
			ReportID: id, ReporterID: report.ReporterID, TargetType: string(report.Target.Type),
			TargetID: report.Target.ID, Reason: string(report.Reason),
		})
	})
}

func (a App) requireReportable(
	ctx context.Context, q db.Querier, reporterID uuid.UUID, target domain.ReportTarget,
) error {
	isFound, err := a.isReportable(ctx, q, reporterID, target)
	if err != nil {
		return err
	}
	if !isFound {
		return errs.NewCode(errs.NotFound, contract.ReportTargetNotFound, "nothing to report there")
	}
	return nil
}

func (a App) isReportable(
	ctx context.Context, q db.Querier, reporterID uuid.UUID, target domain.ReportTarget,
) (bool, error) {
	switch target.Type {
	case domain.ReportUser:
		profiles, err := a.Users.Profiles(ctx, q, []uuid.UUID{target.ID})
		profile, isFound := profiles[target.ID]
		return isFound && profile.Standing != identity.Deleted, err
	case domain.ReportCabal:
		cabals, err := a.Cabals.Cabals(ctx, q, []uuid.UUID{target.ID})
		_, isFound := cabals[target.ID]
		return isFound, errs.Wrap(err, "read cabal")
	case domain.ReportComment:
		comment, err := liveComment(ctx, q, target.ID, contract.ReportTargetNotFound)
		if errs.CodeOf(err) == contract.ReportTargetNotFound || comment.AuthorKind == store.CommentAuthorSystem {
			return false, nil
		}
		if err != nil || comment.ThreadKind != store.CommentThreadCabalChat {
			return true, err
		}
		isMember, err := a.Members.IsMember(ctx, q, comment.CabalID.Bytes, reporterID)
		return isMember, errs.Wrap(err, "read membership")
	}
	return false, nil
}

type AdminOrder struct {
	AdminID  uuid.UUID
	TargetID uuid.UUID
	Reason   string
}

func (a App) ResolveReport(ctx context.Context, order AdminOrder, isCommentRemoved bool) error {
	err := a.byAdmin(ctx, order, func(tx *db.Tx, reason string) error {
		report, err := closeReport(ctx, tx, order, reason)
		if err != nil {
			return err
		}
		if isCommentRemoved {
			if !report.CommentID.Valid {
				return errs.New(errs.InvalidInput, "the report is not about a comment")
			}
			err := removeComment(ctx, tx, order.AdminID, report.CommentID.Bytes, reason)
			if err != nil && errs.CodeOf(err) != contract.CommentNotFound {
				return err
			}
		}
		return audit(ctx, tx, order.AdminID, "report_resolve", "report", order.TargetID, reason)
	})
	if err != nil {
		return err
	}
	if err := a.gaugeOpenReports(ctx, a.UoW); err != nil {
		a.Log.ErrorContext(ctx, "open report gauge is stale", slog.Any("error", err))
	}
	return nil
}

func closeReport(ctx context.Context, tx *db.Tx, order AdminOrder, reason string) (store.Report, error) {
	resolved, err := store.New(tx).ResolveReport(ctx, store.ResolveReportParams{
		ID: order.TargetID, ResolvedBy: order.AdminID, Resolution: reason,
	})
	if err != nil {
		return store.Report{}, errs.Wrap(err, "resolve report")
	}
	if resolved == 0 {
		return store.Report{}, errs.NewCode(errs.NotFound, contract.ReportNotFound, "no such open report")
	}
	report, err := store.New(tx).GetReport(ctx, order.TargetID)
	return report, errs.Wrap(err, "read report")
}

func (a App) RemoveComment(ctx context.Context, order AdminOrder) error {
	return a.byAdmin(ctx, order, func(tx *db.Tx, reason string) error {
		return removeComment(ctx, tx, order.AdminID, order.TargetID, reason)
	})
}

func removeComment(ctx context.Context, tx *db.Tx, adminID, commentID uuid.UUID, reason string) error {
	comment, err := liveComment(ctx, tx, commentID, contract.CommentNotFound)
	if err != nil {
		return err
	}
	if err := deleteComment(ctx, tx, comment, events.ByAdmin(adminID), store.CommentDeleterAdmin); err != nil {
		return err
	}
	return audit(ctx, tx, adminID, "comment_remove", "comment", commentID, reason)
}

func (a App) byAdmin(ctx context.Context, order AdminOrder, run func(tx *db.Tx, reason string) error) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := a.requireAdmin(ctx, tx, order.AdminID); err != nil {
			return err
		}
		reason := strings.TrimSpace(order.Reason)
		if reason == "" {
			return errs.NewCode(errs.InvalidInput, identity.ReasonRequired, "an admin action needs a reason")
		}
		return run(tx, reason)
	})
}

func (a App) requireAdmin(ctx context.Context, q db.Querier, userID uuid.UUID) error {
	isAdmin, err := a.Users.IsAdmin(ctx, q, userID)
	if err != nil {
		return err
	}
	if !isAdmin {
		return errs.NewCode(errs.Forbidden, identity.AdminForbidden, "only an admin may do this")
	}
	return nil
}

func audit(
	ctx context.Context, tx *db.Tx, adminID uuid.UUID, action, targetType string, targetID uuid.UUID, reason string,
) error {
	return emit(ctx, tx, targetID, events.ByAdmin(adminID), events.AdminAction{
		Action: action, TargetType: targetType, TargetID: targetID.String(), Reason: reason,
	})
}

func (a App) gaugeOpenReports(ctx context.Context, q db.Querier) error {
	open, err := store.New(q).CountOpenReports(ctx)
	if err != nil {
		return errs.Wrap(err, "count open reports")
	}
	a.Reports.SetOpenReports(ctx, open)
	return nil
}

type OpenReport struct {
	ID          uuid.UUID `json:"id"`
	ReporterID  uuid.UUID `json:"reporter_id"`
	TargetType  string    `json:"target_type"`
	TargetID    uuid.UUID `json:"target_id"`
	Reason      string    `json:"reason"`
	Note        *string   `json:"note"`
	CommentBody *string   `json:"comment_body"`
	CreatedAt   time.Time `json:"created_at"`
}

type OpenReports struct {
	Reports    []OpenReport `json:"reports"`
	NextCursor *string      `json:"next_cursor"`
}

func (a App) ListOpenReports(ctx context.Context, adminID uuid.UUID, page domain.Page) (OpenReports, error) {
	if err := a.requireAdmin(ctx, a.UoW, adminID); err != nil {
		return OpenReports{}, err
	}
	rows, err := store.New(a.UoW).ListOpenReports(ctx, store.ListOpenReportsParams{
		AfterCreatedAt: page.From.At, AfterID: page.From.ID, MaxRows: page.Limit + 1,
	})
	if err != nil {
		return OpenReports{}, errs.Wrap(err, "list open reports")
	}
	rows, next := cut(rows, page.Limit, func(row store.ListOpenReportsRow) domain.Cursor {
		return domain.Cursor{At: row.Report.CreatedAt, ID: row.Report.ID}
	})
	list := OpenReports{Reports: make([]OpenReport, 0, len(rows)), NextCursor: next}
	for _, row := range rows {
		target := reportTarget(row.Report)
		list.Reports = append(list.Reports, OpenReport{
			ID: row.Report.ID, ReporterID: row.Report.ReporterID, TargetType: string(target.Type), TargetID: target.ID,
			Reason: string(row.Report.Reason), Note: textOrNil(row.Report.Note.String),
			CommentBody: textOrNil(row.CommentBody.String), CreatedAt: row.Report.CreatedAt,
		})
	}
	return list, nil
}

func reportTarget(report store.Report) domain.ReportTarget {
	switch {
	case report.CommentID.Valid:
		return domain.ReportTarget{Type: domain.ReportComment, ID: report.CommentID.Bytes}
	case report.UserID.Valid:
		return domain.ReportTarget{Type: domain.ReportUser, ID: report.UserID.Bytes}
	}
	return domain.ReportTarget{Type: domain.ReportCabal, ID: report.CabalID.Bytes}
}
