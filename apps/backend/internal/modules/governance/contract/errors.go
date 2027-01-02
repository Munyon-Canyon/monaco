package contract

import "github.com/monaco/monaco/apps/backend/internal/platform/errs"

const (
	PotExceeded        errs.Code = "PotExceeded"
	CabalSharesShort   errs.Code = "CabalSharesShort"
	OverTradeCap       errs.Code = "OverTradeCap"
	ProposalNotFound   errs.Code = "ProposalNotFound"
	ProposalClosed     errs.Code = "ProposalClosed"
	NotAVoter          errs.Code = "NotAVoter"
	NotProposer        errs.Code = "NotProposer"
	WithdrawNotAllowed errs.Code = "WithdrawNotAllowed"
	LiveSwapExists     errs.Code = "LiveSwapExists"
)
