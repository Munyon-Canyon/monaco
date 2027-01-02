package contract

import "github.com/monaco/monaco/apps/backend/internal/platform/errs"

const (
	CabalNotFound              errs.Code = "CabalNotFound"
	CabalBanned                errs.Code = "CabalBanned"
	CabalNotActive             errs.Code = "CabalNotActive"
	AlreadyMember              errs.Code = "AlreadyMember"
	RequestPending             errs.Code = "RequestPending"
	NotCabalCreator            errs.Code = "NotCabalCreator"
	NotCabalMember             errs.Code = "NotCabalMember"
	AccessRequestNotPending    errs.Code = "AccessRequestNotPending"
	CannotRevokeAccess         errs.Code = "CannotRevokeAccess"
	InviteExpired              errs.Code = "InviteExpired"
	LeaveHoldsShares           errs.Code = "LeaveHoldsShares"
	LeaveLastMemberPotNotEmpty errs.Code = "LeaveLastMemberPotNotEmpty"
	PriceUnavailable           errs.Code = "PriceUnavailable"
	AlreadyPaused              errs.Code = "AlreadyPaused"
	NoOpsPause                 errs.Code = "NoOpsPause"
	JoinCodeUnknown            errs.Code = "JoinCodeUnknown"
	PhotoInvalid               errs.Code = "PhotoInvalid"
)
