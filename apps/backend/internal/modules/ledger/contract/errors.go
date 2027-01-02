package contract

import "github.com/monaco/monaco/apps/backend/internal/platform/errs"

const (
	PotValueZero        errs.Code = "PotValueZero"
	InsufficientBalance errs.Code = "InsufficientBalance"
	AlreadyPosted       errs.Code = "AlreadyPosted"
	LiveOpExists        errs.Code = "LiveOpExists"
	LiveTopUpExists     errs.Code = "LiveTopUpExists"
	LeaseLost           errs.Code = "LeaseLost"
	IllegalMove         errs.Code = "IllegalMove"
	InvalidPosting      errs.Code = "InvalidPosting"
	LockNotHeld         errs.Code = "LockNotHeld"
)
