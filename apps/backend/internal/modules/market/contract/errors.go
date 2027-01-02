package contract

import "github.com/monaco/monaco/apps/backend/internal/platform/errs"

const (
	AssetNotFound       errs.Code = "AssetNotFound"
	AssetUntradable     errs.Code = "AssetUntradable"
	AssetPaused         errs.Code = "AssetPaused"
	PriceUnavailable    errs.Code = "PriceUnavailable"
	JupiterUnavailable  errs.Code = "JupiterUnavailable"
	UpstreamTimeout     errs.Code = "UpstreamTimeout"
	UpstreamUnavailable errs.Code = "UpstreamUnavailable"
)
