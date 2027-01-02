package domain

import (
	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type FollowSource string

func ParseFollowSource(raw string) (FollowSource, error) {
	switch raw {
	case "profile", "cabal", "feed", "suggested":
		return FollowSource(raw), nil
	}
	return "", errs.New(errs.InvalidInput, "no such follow source")
}

type MuteType string

const (
	MuteKind  MuteType = "kind"
	MuteCabal MuteType = "cabal"
	MuteAsset MuteType = "asset"
	MuteUser  MuteType = "user"
	MuteItem  MuteType = "item"
)

type MuteTarget struct {
	Type MuteType
	Kind string
	ID   uuid.UUID
}

func ParseMuteTarget(rawType, rawID string) (MuteTarget, error) {
	target := MuteTarget{Type: MuteType(rawType)}
	switch target.Type {
	case MuteKind:
		switch rawID {
		case "proposal", "trade", "price_move", "cabal_created", "member_joined", "reply", "threshold":
			target.Kind = rawID
			return target, nil
		}
		return MuteTarget{}, errs.New(errs.InvalidInput, "no such kind of post")
	case MuteCabal, MuteAsset, MuteUser, MuteItem:
		id, err := uuid.Parse(rawID)
		if err != nil {
			return MuteTarget{}, errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "read mute target")
		}
		target.ID = id
		return target, nil
	}
	return MuteTarget{}, errs.New(errs.InvalidInput, "no such mute target")
}

type ReportTargetType string

const (
	ReportComment ReportTargetType = "comment"
	ReportUser    ReportTargetType = "user"
	ReportCabal   ReportTargetType = "cabal"
)

type ReportTarget struct {
	Type ReportTargetType
	ID   uuid.UUID
}

func ParseReportTarget(rawType string, id uuid.UUID) (ReportTarget, error) {
	target := ReportTarget{Type: ReportTargetType(rawType), ID: id}
	switch target.Type {
	case ReportComment, ReportUser, ReportCabal:
		return target, nil
	}
	return ReportTarget{}, errs.New(errs.InvalidInput, "no such report target")
}

type ReportReason string

func ParseReportReason(raw string) (ReportReason, error) {
	switch raw {
	case "spam", "abuse", "other":
		return ReportReason(raw), nil
	}
	return "", errs.New(errs.InvalidInput, "no such report reason")
}
