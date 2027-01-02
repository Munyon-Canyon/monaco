package wire

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal"
	cabalapp "github.com/monaco/monaco/apps/backend/internal/modules/cabal/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding"
	fundingapp "github.com/monaco/monaco/apps/backend/internal/modules/funding/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance"
	governanceapp "github.com/monaco/monaco/apps/backend/internal/modules/governance/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity"
	identityapp "github.com/monaco/monaco/apps/backend/internal/modules/identity/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger"
	"github.com/monaco/monaco/apps/backend/internal/modules/market"
	marketapp "github.com/monaco/monaco/apps/backend/internal/modules/market/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/notify"
	"github.com/monaco/monaco/apps/backend/internal/modules/ops"
	opsapp "github.com/monaco/monaco/apps/backend/internal/modules/ops/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking"
	"github.com/monaco/monaco/apps/backend/internal/modules/social"
	socialapp "github.com/monaco/monaco/apps/backend/internal/modules/social/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading"
	tradingapp "github.com/monaco/monaco/apps/backend/internal/modules/trading/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury"
	treasuryapp "github.com/monaco/monaco/apps/backend/internal/modules/treasury/app"
	treasurycontract "github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/apns"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/clock"
	"github.com/monaco/monaco/apps/backend/internal/platform/coingecko"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
	"github.com/monaco/monaco/apps/backend/internal/platform/jupiter"
)

type External struct {
	Privy      auth.Privy
	PotWallets cabalapp.PotWallets
	Pictures   identityapp.PhotoStore
	Chain      fundingapp.Chain
	Relayer    fundingapp.Signer
	Transfers  treasuryapp.Transfers
	Swaps      tradingapp.Signer
	Jupiter    jupiter.SwapAPI
	Prices     jupiter.PriceAPI
	XStocks    marketapp.XStocks
	CoinGecko  coingecko.HistoryAPI
	APNS       apns.Client
	Realtime   socialapp.Realtime
	Reports    socialapp.ReportGauge
	PostHog    opsapp.PostHog
}

type Config struct {
	USDC          string
	WebhookSecret string
	External      External
	UoW           *db.UnitOfWork
	Log           *slog.Logger
	Now           func() time.Time
}

type Backend struct {
	Config
	identity   identity.Module
	notify     notify.Module
	ops        ops.Module
	market     market.Module
	cabal      cabal.Module
	funding    funding.Module
	treasury   treasury.Module
	trading    trading.Module
	governance governance.Module
	social     social.Module
	ranking    ranking.Module
	jobs       ranking.Jobs
	idem       *idem.Store
}

func New(c Config) Backend {
	b := Backend{Config: c, idem: idem.NewStore(c.UoW, c.Now)}
	book := ledger.New(c.UoW, c.External.Chain, c.Now)
	balances := treasury.NewBalances(book.Store, book.Reader, c.USDC)
	b.market = market.New(market.Deps{
		UoW: c.UoW, Jupiter: c.External.Prices, XStocks: c.External.XStocks, CoinGecko: c.External.CoinGecko,
		Now: c.Now, Pause: clock.Wait, Log: c.Log,
	})
	pots := treasury.NewPots(book.Store, book.Reader, b.market.Catalog, b.market.Prices, c.USDC, c.Now)
	b.identity = identity.New(identity.Deps{
		UoW: c.UoW, Privy: c.External.Privy, Balances: balances, Photos: c.External.Pictures, Log: c.Log, Now: c.Now,
	})
	b.notify = notify.New(notify.Deps{
		UoW: c.UoW, Authenticate: b.identity.Authenticate, Users: b.identity.Users, Devices: b.identity.Devices,
		APNS: c.External.APNS, Log: c.Log, Now: c.Now,
	})
	b.ops = ops.New(ops.Deps{
		UoW: c.UoW, Authenticate: b.identity.Authenticate, Users: b.identity.Users, PostHog: c.External.PostHog,
		Log: c.Log, Now: c.Now,
	})
	b.cabal = cabal.New(cabal.Deps{
		UoW: c.UoW, Authenticate: b.identity.Authenticate, People: b.identity.Users, Admins: b.identity.Users,
		Blocks: b.identity.Blocks, Wallets: b.identity.Wallets, PotWallets: c.External.PotWallets,
		Balances: balances, Pots: pots, Pictures: c.External.Pictures, GlobalPause: b.ops.GlobalPause,
		Log: c.Log, Now: c.Now,
	})
	b.addMoney(book)
	b.addTalk(book, pots)
	return b
}

func (b *Backend) addMoney(book ledger.Module) {
	c := b.Config
	b.funding = funding.New(funding.Deps{
		UoW: c.UoW, Authenticate: b.identity.Authenticate, Ledger: book.Store, Reader: book.Reader, Cycle: book.Cycle,
		Wallets: b.identity.Wallets, Chain: c.External.Chain, Signer: c.External.Relayer, Assets: b.market.Assets,
		Prices: b.market.Prices, Pauses: b.cabal.Lifecycle, USDC: c.USDC, WebhookSecret: c.WebhookSecret,
		Log: c.Log, Now: c.Now, Wait: clock.Wait,
	})
	b.treasury = treasury.New(treasury.Deps{Authenticate: b.identity.Authenticate, App: treasuryapp.App{
		UoW: c.UoW, Store: book.Store, Reader: book.Reader, Cycle: book.Cycle, Users: b.identity.Users,
		Wallets: b.identity.Wallets, Cabals: b.cabal.Cabals, Members: b.cabal.Members, Lifecycle: b.cabal.Lifecycle,
		Catalog: b.market.Catalog, Prices: b.market.Prices, Transfers: c.External.Transfers, Rent: b.funding.TopUps,
		USDC: c.USDC, Log: c.Log, Now: c.Now,
	}})
	b.trading = trading.New(tradingapp.App{
		UoW: c.UoW,
		Money: tradingapp.Money{
			Store: book.Store, Reader: book.Reader, Cycle: book.Cycle, Chain: c.External.Chain, USDCMint: c.USDC,
		},
		Proposals: governanceapp.Proposals{}, Cabals: b.cabal.Cabals, Members: b.cabal.Members,
		Lifecycle: b.cabal.Lifecycle, Assets: b.market.Assets, Prices: b.market.Prices, Catalog: b.market.Catalog,
		TopUps: b.funding.TopUps, Signer: c.External.Swaps, Jupiter: c.External.Jupiter,
		Wallets: b.identity.Wallets, People: b.identity.Users, Log: c.Log, Now: c.Now,
	}, b.identity.Authenticate)
	b.governance = governance.New(governance.Deps{
		App: governanceapp.App{
			UoW: c.UoW, Users: b.identity.Users, Cabals: b.cabal.Cabals, Members: b.cabal.Members,
			Assets: b.market.Assets, Prices: b.market.Prices, Quotes: b.trading.Quotes, Swaps: b.trading.Swaps,
			Pots: b.treasury.Pots, USDC: c.USDC, Now: c.Now,
		},
		Authenticate: b.identity.Authenticate, Log: c.Log,
	})
}

func (b *Backend) addTalk(book ledger.Module, pots treasurycontract.Pots) {
	c := b.Config
	b.social = social.New(social.Deps{
		UoW: c.UoW, Authenticate: b.identity.Authenticate, Users: b.identity.Users, Blocks: b.identity.Blocks,
		Cabals: b.cabal.Cabals, Members: b.cabal.Members, Proposals: b.governance.Proposals,
		Trades: b.trading.Trades, Catalog: b.market.Catalog, Realtime: c.External.Realtime,
		Reports: c.External.Reports, Log: c.Log, Now: c.Now,
	})
	b.ranking = ranking.New(ranking.Deps{
		UoW: c.UoW, Authenticate: b.identity.Authenticate, Census: b.cabal.Census, Cabals: b.cabal.Cabals,
		Members: b.cabal.Members, People: b.identity.Users, Blocks: b.identity.Blocks, Follows: b.social.Follows,
		Log: c.Log,
	})
	b.jobs = ranking.NewJobs(ranking.JobDeps{
		UoW: c.UoW, Cabals: b.cabal.Census, Pots: pots, Ledger: book.Reader, Catalog: b.market.Catalog,
		Prices: b.market.Prices, History: b.market.History, USDC: c.USDC, Publisher: c.External.Realtime,
		Log: c.Log, Now: c.Now,
	})
}

func (b Backend) Routes() http.Handler {
	mux := http.NewServeMux()
	for _, routes := range []map[string]http.Handler{
		b.identity.Routes, b.notify.Routes, b.ops.Routes, b.cabal.Routes, b.funding.Routes, b.treasury.Routes,
		b.trading.Routes, b.governance.Routes, b.social.Routes, b.ranking.Routes,
	} {
		for pattern, handler := range routes {
			mux.Handle(pattern, handler)
		}
	}
	return mux
}
