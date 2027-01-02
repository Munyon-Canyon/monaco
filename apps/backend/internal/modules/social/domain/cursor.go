package domain

import (
	"encoding/base64"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const (
	defaultPageSize = 20
	maxPageSize     = 50
)

type Cursor struct {
	At time.Time
	ID uuid.UUID
}

type Page struct {
	From  Cursor
	Limit int32
}

func NewestFirst() Cursor {
	return Cursor{At: time.Date(9999, time.January, 1, 0, 0, 0, 0, time.UTC), ID: uuid.Max}
}

func OldestFirst() Cursor { return Cursor{At: time.Unix(0, 0)} }

func (c Cursor) String() string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(c.At.UnixMicro(), 10) + "." + c.ID.String()))
}

func ParsePage(rawCursor, rawLimit string, first Cursor) (Page, error) {
	page := Page{From: first, Limit: defaultPageSize}
	if rawLimit != "" {
		limit, err := strconv.ParseInt(rawLimit, 10, 32)
		if err != nil || limit < 1 || limit > maxPageSize {
			return Page{}, errs.New(errs.InvalidInput, "a page has 1 to 50 rows")
		}
		page.Limit = int32(limit)
	}
	if rawCursor == "" {
		return page, nil
	}
	cursor, err := parseCursor(rawCursor)
	page.From = cursor
	return page, err
}

func parseCursor(raw string) (Cursor, error) {
	text, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return Cursor{}, badCursor(err)
	}
	at, id, _ := strings.Cut(string(text), ".")
	micros, err := strconv.ParseInt(at, 10, 64)
	if err != nil {
		return Cursor{}, badCursor(err)
	}
	if micros < 0 || micros > NewestFirst().At.UnixMicro() {
		return Cursor{}, errs.New(errs.InvalidInput, "the cursor is out of range")
	}
	parsed, err := uuid.Parse(id)
	if err != nil {
		return Cursor{}, badCursor(err)
	}
	return Cursor{At: time.UnixMicro(micros), ID: parsed}, nil
}

func badCursor(err error) error {
	return errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "read cursor")
}
