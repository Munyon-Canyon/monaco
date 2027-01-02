package contract

import "github.com/monaco/monaco/apps/backend/internal/platform/errs"

const (
	AssetUntradable    errs.Code = "AssetUntradable"
	AssetPaused        errs.Code = "AssetPaused"
	CabalPaused        errs.Code = "CabalPaused"
	InsufficientFunds  errs.Code = "InsufficientFunds"
	PriceMoved         errs.Code = "PriceMoved"
	PriceUnavailable   errs.Code = "PriceUnavailable"
	NoRoute            errs.Code = "NoRoute"
	JupiterUnavailable errs.Code = "JupiterUnavailable"
	SwapFailed         errs.Code = "SwapFailed"
	SwapNotFound       errs.Code = "SwapNotFound"
	SwapNotRetryable   errs.Code = "SwapNotRetryable"
	SwapNotStuck       errs.Code = "SwapNotStuck"
	NotCabalMember     errs.Code = "NotCabalMember"
	ProposalVoided     errs.Code = "ProposalVoided"
	RPCUnavailable     errs.Code = "RPCUnavailable"
)
