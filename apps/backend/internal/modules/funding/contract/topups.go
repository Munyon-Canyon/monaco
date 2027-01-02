package contract

import "context"

type TopUps interface {
	EnsureRent(ctx context.Context, address string) error
}
