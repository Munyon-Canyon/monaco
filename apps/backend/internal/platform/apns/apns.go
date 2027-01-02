package apns

import (
	"context"
	"encoding/json"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const (
	Unavailable errs.Code = "APNSUnavailable"
	AuthFailed  errs.Code = "APNSAuthFailed"
	PhoneGone   errs.Code = "APNSPhoneGone"
	Rejected    errs.Code = "APNSRejected"
)

type Environment string

const (
	Sandbox    Environment = "sandbox"
	Production Environment = "production"
)

type Push struct {
	Token       string
	Environment Environment
	CollapseID  string
	Title       string
	Body        string
	Data        json.RawMessage
}

type Client interface {
	Send(ctx context.Context, push Push) error
}
