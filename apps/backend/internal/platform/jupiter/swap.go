package jupiter

import (
	"context"
	"encoding/json"
	"math/big"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const (
	NoRoute errs.Code = "NoRoute"

	SlippageExceeded = "0x1771"
)

type QuoteRequest struct {
	InputMint   string
	OutputMint  string
	Amount      *big.Int
	SlippageBps int32
}

type Quote struct {
	QuoteRequest
	OutAmount *big.Int
	Raw       json.RawMessage
}

type SwapTerms struct {
	Owner       string
	InputMint   string
	InputAmount *big.Int
	OutputMint  string
	OutputOwner string
	MinOutput   *big.Int
}

type SwapAPI interface {
	Quote(ctx context.Context, request QuoteRequest) (Quote, error)
	BuildSwap(ctx context.Context, quote Quote, owner string) (unsignedTx []byte, err error)
	DecodeSwap(unsignedTx []byte) (SwapTerms, error)
}
