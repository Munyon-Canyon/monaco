package domain

import (
	"strings"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type DeadLetterID struct {
	Consumer string
	EventID  uuid.UUID
}

func (id DeadLetterID) String() string { return id.Consumer + ":" + id.EventID.String() }

func ParseDeadLetterID(raw string) (DeadLetterID, error) {
	consumer, rawEventID, _ := strings.Cut(raw, ":")
	eventID, err := uuid.Parse(rawEventID)
	if err != nil || consumer == "" {
		return DeadLetterID{}, errs.New(errs.InvalidInput, "a dead letter id is <consumer>:<event id>")
	}
	return DeadLetterID{Consumer: consumer, EventID: eventID}, nil
}
