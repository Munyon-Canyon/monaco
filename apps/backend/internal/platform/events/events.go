package events

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type ActorKind string

const (
	ActorUser   ActorKind = "user"
	ActorAdmin  ActorKind = "admin"
	ActorSystem ActorKind = "system"
)

type Actor struct {
	Kind ActorKind `json:"kind"`
	ID   uuid.UUID `json:"id"`
}

func ByUser(id uuid.UUID) Actor  { return Actor{Kind: ActorUser, ID: id} }
func ByAdmin(id uuid.UUID) Actor { return Actor{Kind: ActorAdmin, ID: id} }
func BySystem() Actor            { return Actor{Kind: ActorSystem} }

type Payload interface {
	EventType() string
	EventVersion() int32
}

type Event struct {
	Type    string          `json:"type"`
	Version int32           `json:"version"`
	Subject string          `json:"subject"`
	Actor   Actor           `json:"actor"`
	Payload json.RawMessage `json:"payload"`
}

type Envelope struct {
	Event
	ID         uuid.UUID `json:"id"`
	OccurredAt time.Time `json:"occurred_at"`
}

func New(subject string, actor Actor, payload Payload) (Event, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return Event{}, errs.Wrap(err, "encode event "+payload.EventType())
	}
	return Event{
		Type: payload.EventType(), Version: payload.EventVersion(), Subject: subject, Actor: actor, Payload: body,
	}, nil
}

func Decode[T Payload](e Event) (T, error) {
	var payload T
	if e.Type != payload.EventType() || e.Version != payload.EventVersion() {
		return payload, errs.New(errs.InvalidInput, "event "+e.Type+" is not the expected type and version")
	}
	if err := json.Unmarshal(e.Payload, &payload); err != nil {
		return payload, errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "decode event "+e.Type)
	}
	return payload, nil
}
