package domain

import (
	"slices"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func ParseReportedOnrampStatus(text string) (string, error) {
	if !slices.Contains([]string{"confirmed", "submitted", "cancelled", "failed"}, text) {
		return "", errs.New(errs.InvalidInput, "report confirmed, submitted, cancelled or failed")
	}
	return text, nil
}
