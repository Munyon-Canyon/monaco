package domain

import (
	"slices"
	"strconv"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Range string

const (
	Hour  Range = "1H"
	Day   Range = "1D"
	Week  Range = "1W"
	Month Range = "1M"
	All   Range = "ALL"
)

const (
	defaultLimit = 50
	maxLimit     = 100
)

type Page struct {
	Range Range
	Skip  int32
	Limit int32
}

func ParsePage(rangeText, cursor, limit string) (Page, error) {
	page := Page{Range: Range(rangeText), Limit: defaultLimit}
	if !slices.Contains([]Range{Hour, Day, Week, Month, All}, page.Range) {
		return Page{}, errs.New(errs.InvalidInput, "range is one of 1H, 1D, 1W, 1M and ALL")
	}
	if cursor != "" {
		skip, err := strconv.ParseInt(cursor, 10, 32)
		if err != nil || skip < 0 {
			return Page{}, errs.New(errs.InvalidInput, "the cursor is not one this board returned")
		}
		page.Skip = int32(skip)
	}
	if limit != "" {
		rows, err := strconv.ParseInt(limit, 10, 32)
		if err != nil || rows < 1 || rows > maxLimit {
			return Page{}, errs.New(errs.InvalidInput, "limit is between 1 and 100")
		}
		page.Limit = int32(rows)
	}
	return page, nil
}

func (p Page) Next() string { return strconv.FormatInt(int64(p.Skip)+int64(p.Limit), 10) }
