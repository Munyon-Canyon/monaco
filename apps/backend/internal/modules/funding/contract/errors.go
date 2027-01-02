package contract

import "github.com/monaco/monaco/apps/backend/internal/platform/errs"

const (
	RPCUnavailable          errs.Code = "RPCUnavailable"
	OnrampLinkInvalid       errs.Code = "OnrampLinkInvalid"
	OnrampLinkExpired       errs.Code = "OnrampLinkExpired"
	OnrampInvalidTransition errs.Code = "OnrampInvalidTransition"
	Dust                    errs.Code = "Dust"
	UnknownAsset            errs.Code = "UnknownAsset"
	SenderUnknown           errs.Code = "SenderUnknown"
	BounceFailed            errs.Code = "BounceFailed"
	InvalidAddress          errs.Code = "InvalidAddress"
	WithdrawToOwnWallet     errs.Code = "WithdrawToOwnWallet"
	InsufficientFunds       errs.Code = "InsufficientFunds"
	ReauthRequired          errs.Code = "ReauthRequired"
	StepUpRequired          errs.Code = "StepUpRequired"
	StepUpMismatch          errs.Code = "StepUpMismatch"
	WithdrawFailed          errs.Code = "WithdrawFailed"
	TopUpLimit              errs.Code = "TopUpLimit"
	TopUpPending            errs.Code = "TopUpPending"
)
