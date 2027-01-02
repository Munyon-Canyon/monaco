package domain

import (
	"strings"
	"unicode/utf8"

	"github.com/monaco/monaco/apps/backend/internal/modules/social/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const (
	maxBodyLength = 2000
	maxNoteLength = 500
)

type Body string

func ParseCommentBody(raw string) (Body, error) { return parseBody(raw, errs.InvalidInput) }

func ParseChatBody(raw string) (Body, error) { return parseBody(raw, contract.ChatBodyInvalid) }

func parseBody(raw string, code errs.Code) (Body, error) {
	body := strings.TrimSpace(raw)
	if body == "" || !isStorable(body, maxBodyLength) {
		return "", errs.NewCode(errs.InvalidInput, code, "a message has 1 to 2000 characters")
	}
	return Body(body), nil
}

type Note string

func ParseNote(raw string) (Note, error) {
	note := strings.TrimSpace(raw)
	if !isStorable(note, maxNoteLength) {
		return "", errs.New(errs.InvalidInput, "a report note has at most 500 characters")
	}
	return Note(note), nil
}

func isStorable(text string, maxLength int) bool {
	return utf8.ValidString(text) && !strings.ContainsRune(text, 0) && utf8.RuneCountInString(text) <= maxLength
}

type Emoji string

func ParseEmoji(raw string) (Emoji, error) {
	switch raw {
	case "thumbs_up", "heart", "joy", "party", "eyes", "muscle":
		return Emoji(raw), nil
	}
	return "", errs.New(errs.InvalidInput, "no such reaction")
}
