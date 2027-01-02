package jupitertest

import (
	"context"
	"encoding/json"
	"math/big"
	"sync"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/jupiter"
)

type rate struct{ out, in int64 }

type swapTx struct {
	Owner       string   `json:"owner"`
	InputMint   string   `json:"input_mint"`
	InputAmount *big.Int `json:"input_amount"`
	OutputMint  string   `json:"output_mint"`
	OutputOwner string   `json:"output_owner"`
	MinOutput   *big.Int `json:"min_output"`
}

type Swaps struct {
	mu      sync.Mutex
	isDown  bool
	rates   map[[2]string]rate
	quoted  int
	tamper  func(terms *jupiter.SwapTerms)
	onQuote func()
}

func NewSwaps() *Swaps { return &Swaps{rates: map[[2]string]rate{}} }

func (s *Swaps) SetRate(inputMint, outputMint string, out, in int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rates[[2]string{inputMint, outputMint}] = rate{out, in}
}

func (s *Swaps) RemoveRoutes() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rates = map[[2]string]rate{}
}

func (s *Swaps) SetDown(isDown bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.isDown = isDown
}

func (s *Swaps) Tamper(change func(terms *jupiter.SwapTerms)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tamper = change
}

func (s *Swaps) OnQuote(run func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onQuote = run
}

func (s *Swaps) QuoteCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.quoted
}

func (s *Swaps) Quote(_ context.Context, request jupiter.QuoteRequest) (jupiter.Quote, error) {
	s.mu.Lock()
	run := s.onQuote
	s.mu.Unlock()
	if run != nil {
		run()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.quoted++
	if s.isDown {
		return jupiter.Quote{}, errs.New(errs.Unavailable, "jupiter is down")
	}
	r, isRouted := s.rates[[2]string{request.InputMint, request.OutputMint}]
	if !isRouted {
		return jupiter.Quote{}, errs.NewCode(errs.Conflict, jupiter.NoRoute, "jupiter found no route")
	}
	out := new(big.Int).Mul(request.Amount, big.NewInt(r.out))
	return jupiter.Quote{QuoteRequest: request, OutAmount: out.Quo(out, big.NewInt(r.in))}, nil
}

func (s *Swaps) BuildSwap(_ context.Context, quote jupiter.Quote, owner string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.isDown {
		return nil, errs.New(errs.Unavailable, "jupiter is down")
	}
	minOutput := new(big.Int).Mul(quote.OutAmount, big.NewInt(int64(10_000-quote.SlippageBps)))
	terms := jupiter.SwapTerms{
		Owner: owner, InputMint: quote.InputMint, InputAmount: quote.Amount,
		OutputMint: quote.OutputMint, OutputOwner: owner, MinOutput: minOutput.Quo(minOutput, big.NewInt(10_000)),
	}
	if s.tamper != nil {
		s.tamper(&terms)
	}
	body, err := json.Marshal(swapTx(terms))
	return body, errs.Wrap(err, "encode swap")
}

func (*Swaps) DecodeSwap(unsignedTx []byte) (jupiter.SwapTerms, error) {
	var tx swapTx
	if err := json.Unmarshal(unsignedTx, &tx); err != nil {
		return jupiter.SwapTerms{}, errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "decode swap")
	}
	return jupiter.SwapTerms(tx), nil
}
