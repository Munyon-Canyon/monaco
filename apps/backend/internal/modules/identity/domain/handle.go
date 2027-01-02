package domain

import (
	"regexp"
	"slices"
	"strings"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Handle string

func ParseHandle(raw string) (Handle, error) {
	name := strings.ToLower(raw)
	if isWellFormed, _ := regexp.MatchString(`^[a-z0-9_]{3,20}$`, name); !isWellFormed {
		return "", errs.NewCode(errs.InvalidInput, contract.HandleInvalid,
			"a handle has 3 to 20 letters, digits or underscores")
	}
	if slices.Contains(reservedHandles(), name) {
		return "", errs.NewCode(errs.Conflict, contract.HandleReserved, "the handle is reserved")
	}
	return Handle(name), nil
}

func reservedHandles() []string {
	return []string{
		"admin", "api", "app", "billing", "cabal", "cabals", "help", "mod", "moderator", "monaco", "monacolabs",
		"null", "official", "root", "security", "settings", "staff", "support", "system", "team", "undefined",
	}
}
