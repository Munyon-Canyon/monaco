package app

import (
	"context"
	"encoding/json"
)

type Publisher interface {
	Publish(ctx context.Context, channel, messageID string, body json.RawMessage) error
}
