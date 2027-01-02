package contract

import "github.com/monaco/monaco/apps/backend/internal/platform/errs"

const (
	LoginMethodNotAllowed errs.Code = "LoginMethodNotAllowed"
	AccountDeleted        errs.Code = "AccountDeleted"
	PrivyUnavailable      errs.Code = "PrivyUnavailable"
	HandleInvalid         errs.Code = "HandleInvalid"
	HandleReserved        errs.Code = "HandleReserved"
	HandleTaken           errs.Code = "HandleTaken"
	DisplayNameInvalid    errs.Code = "DisplayNameInvalid"
	PhotoInvalid          errs.Code = "PhotoInvalid"
	StorageUnavailable    errs.Code = "StorageUnavailable"
	AccountHasPositions   errs.Code = "AccountHasPositions"
	AccountHasBalance     errs.Code = "AccountHasBalance"
)
