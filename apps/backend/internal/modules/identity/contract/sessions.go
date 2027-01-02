package contract

import (
	"context"

	"github.com/google/uuid"
)

type Sessions interface {
	Authenticate(ctx context.Context, token string) (uuid.UUID, error)
}
