package domain

import (
	"regexp"
	"strings"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

var deviceToken = regexp.MustCompile(`^[0-9a-f]{64,200}$`) //nolint:gochecknoglobals // compiled once

type DeviceToken string

func ParseDeviceToken(raw string) (DeviceToken, error) {
	token := strings.ToLower(raw)
	if !deviceToken.MatchString(token) {
		return "", errs.New(errs.InvalidInput, "the device token is 64 to 200 hex characters")
	}
	return DeviceToken(token), nil
}

type Environment string

func ParseEnvironment(raw string) (Environment, error) {
	if raw != "sandbox" && raw != "production" {
		return "", errs.New(errs.InvalidInput, "the environment is sandbox or production")
	}
	return Environment(raw), nil
}
