package jupiter

import "context"

type PriceAPI interface {
	MicrosPerShare(ctx context.Context, mints []string) (map[string]int64, error)
}
