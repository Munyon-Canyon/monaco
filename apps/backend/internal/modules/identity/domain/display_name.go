package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const maxDisplayNameLength = 32

type DisplayName string

func ParseDisplayName(raw string) (DisplayName, error) {
	name := strings.Join(strings.Fields(raw), " ")
	isNamed := strings.ContainsFunc(name, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) })
	if !isNamed || utf8.RuneCountInString(name) > maxDisplayNameLength || strings.ContainsFunc(name, isHidden) {
		return "", errs.NewCode(errs.InvalidInput, contract.DisplayNameInvalid,
			"a display name has 1 to 32 visible characters and at least one letter or number")
	}
	return DisplayName(name), nil
}

func isHidden(r rune) bool {
	return r == utf8.RuneError || !unicode.IsPrint(r) || unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r)
}
