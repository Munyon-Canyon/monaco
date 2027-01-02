package contract

import "github.com/monaco/monaco/apps/backend/internal/platform/errs"

const (
	PricesStale        errs.Code = "PricesStale"
	ConservationBroken errs.Code = "ConservationBroken"
	CabalNotFound      errs.Code = "CabalNotFound"
)
