package events_test

import (
	"testing"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type funded struct {
	Amount string `json:"amount"`
}

func (funded) EventType() string   { return "cabal.funded" }
func (funded) EventVersion() int32 { return 1 }

func TestDecodeReturnsWhatNewEncodedAndRefusesAnotherVersion(t *testing.T) {
	t.Parallel()
	event, err := events.New("cabal-1", events.BySystem(), funded{Amount: "5"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := events.Decode[funded](event)
	if err != nil || got.Amount != "5" {
		t.Fatalf("got %+v, %v", got, err)
	}
	event.Version = 2
	if _, err := events.Decode[funded](event); errs.CodeOf(err) != errs.InvalidInput {
		t.Fatalf("a version 2 payload was decoded as version 1: %v", err)
	}
}
