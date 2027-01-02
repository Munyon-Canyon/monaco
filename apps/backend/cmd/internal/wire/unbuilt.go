package wire

import (
	"context"
	"encoding/json"
	"math/big"

	"github.com/google/uuid"

	fundingapp "github.com/monaco/monaco/apps/backend/internal/modules/funding/app"
	fundingdomain "github.com/monaco/monaco/apps/backend/internal/modules/funding/domain"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	marketapp "github.com/monaco/monaco/apps/backend/internal/modules/market/app"
	opsapp "github.com/monaco/monaco/apps/backend/internal/modules/ops/app"
	treasuryapp "github.com/monaco/monaco/apps/backend/internal/modules/treasury/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/apns"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/coingecko"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/jupiter"
)

func NotBuilt() External {
	return External{
		Privy: noPrivy{}, PotWallets: noPrivy{}, Pictures: noPictures{}, Chain: noSolana{}, Relayer: noRelayer{},
		Transfers: noTransfers{}, Swaps: noRelayer{}, Jupiter: noJupiter{}, Prices: noJupiter{}, XStocks: noStocks{},
		CoinGecko: noStocks{}, APNS: noPushes{}, Realtime: noAbly{}, Reports: noAbly{}, PostHog: noPushes{},
	}
}

func notBuilt(what string) error { return errs.New(errs.Unavailable, what+" is not built yet") }

type (
	noPrivy     struct{}
	noPictures  struct{}
	noSolana    struct{}
	noRelayer   struct{}
	noTransfers struct{}
	noJupiter   struct{}
	noStocks    struct{}
	noPushes    struct{}
	noAbly      struct{}
)

func (noPrivy) VerifyToken(context.Context, string) (string, error) {
	return "", notBuilt("the Privy client")
}

func (noPrivy) LoginMethods(context.Context, string) ([]auth.LoginMethod, error) {
	return nil, notBuilt("the Privy client")
}

func (noPrivy) FindOrCreateWallet(context.Context, string) (auth.Wallet, error) {
	return auth.Wallet{}, notBuilt("the Privy client")
}

func (noPrivy) FindOrCreatePotWallet(context.Context, string) (auth.Wallet, error) {
	return auth.Wallet{}, notBuilt("the Privy client")
}

func (noPictures) Put(context.Context, string, string, []byte) error {
	return notBuilt("photo storage")
}

func (noPictures) URL(key string) string { return key }

func (noSolana) Broadcast(context.Context, []byte) error { return notBuilt("the Solana client") }

func (noSolana) FinalizedHead(context.Context) (ledger.FinalizedHead, error) {
	return ledger.FinalizedHead{}, notBuilt("the Solana client")
}

func (noSolana) Status(context.Context, string, int64) (ledger.Sighting, error) {
	return ledger.Sighting{}, notBuilt("the Solana client")
}

func (noSolana) TokenAccounts(context.Context, string) ([]fundingapp.TokenAccount, error) {
	return nil, notBuilt("the Solana client")
}

func (noSolana) TransactionsAfter(context.Context, string, string) ([]fundingdomain.Transaction, error) {
	return nil, notBuilt("the Solana client")
}

func (noSolana) Lamports(context.Context, string) (int64, error) {
	return 0, notBuilt("the Solana client")
}

func (noRelayer) SignTransfer(context.Context, fundingapp.Transfer) (ledger.SignedTx, error) {
	return ledger.SignedTx{}, notBuilt("the relayer")
}

func (noRelayer) SignTopUp(context.Context, string, int64) (ledger.SignedTx, error) {
	return ledger.SignedTx{}, notBuilt("the relayer")
}

func (noRelayer) ReleaseSponsorship(context.Context, *db.Tx, uuid.UUID) error {
	return notBuilt("the relayer")
}

func (noRelayer) SignSwap(context.Context, identity.Wallet, []byte) (ledger.SignedTx, error) {
	return ledger.SignedTx{}, notBuilt("the swap signer")
}

func (noTransfers) Sign(context.Context, treasuryapp.Transfer) (ledger.SignedTx, error) {
	return ledger.SignedTx{}, notBuilt("the transfer signer")
}

func (noTransfers) TokenBalance(context.Context, string, string) (ledger.Amount, error) {
	return ledger.Amount{}, notBuilt("the Solana client")
}

func (noJupiter) Quote(context.Context, jupiter.QuoteRequest) (jupiter.Quote, error) {
	return jupiter.Quote{}, notBuilt("the Jupiter client")
}

func (noJupiter) BuildSwap(context.Context, jupiter.Quote, string) ([]byte, error) {
	return nil, notBuilt("the Jupiter client")
}

func (noJupiter) DecodeSwap([]byte) (jupiter.SwapTerms, error) {
	return jupiter.SwapTerms{InputAmount: new(big.Int), MinOutput: new(big.Int)}, notBuilt("the Jupiter client")
}

func (noJupiter) MicrosPerShare(context.Context, []string) (map[string]int64, error) {
	return nil, notBuilt("the Jupiter client")
}

func (noStocks) Tokens(context.Context) ([]marketapp.Token, error) {
	return nil, notBuilt("the xStocks client")
}

func (noStocks) DailyPrices(context.Context, string) ([]coingecko.DailyPrice, error) {
	return nil, notBuilt("the CoinGecko client")
}

func (noPushes) Send(context.Context, apns.Push) error { return notBuilt("the APNs client") }

func (noPushes) Capture(context.Context, opsapp.Capture) error { return notBuilt("the PostHog client") }

func (noAbly) Publish(context.Context, string, string, json.RawMessage) error {
	return notBuilt("the Ably client")
}

func (noAbly) Token(context.Context, uuid.UUID, []string) (json.RawMessage, error) {
	return nil, notBuilt("the Ably client")
}

func (noAbly) Revoke(context.Context, uuid.UUID) error { return notBuilt("the Ably client") }

func (noAbly) SetOpenReports(context.Context, int64) {}
