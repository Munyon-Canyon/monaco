package contract

import "github.com/monaco/monaco/apps/backend/internal/platform/errs"

const (
	InsufficientFunds     errs.Code = "InsufficientFunds"
	CabalPaused           errs.Code = "CabalPaused"
	PotValueZero          errs.Code = "PotValueZero"
	InsufficientShares    errs.Code = "InsufficientShares"
	CashOutInProgress     errs.Code = "CashOutInProgress"
	PotValueChanged       errs.Code = "PotValueChanged"
	RPCUnavailable        errs.Code = "RPCUnavailable"
	SwapFailed            errs.Code = "SwapFailed"
	TransferRejected      errs.Code = "TransferRejected"
	TransferExpired       errs.Code = "TransferExpired"
	FundRefundNotLanded   errs.Code = "FundRefundNotLanded"
	FundRefundPriceable   errs.Code = "FundRefundPriceable"
	FundRefundTreasuryLow errs.Code = "FundRefundTreasuryLow"
	FundRefundRejected    errs.Code = "FundRefundRejected"
	FundRefundExpired     errs.Code = "FundRefundExpired"
)
