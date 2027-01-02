package localenv

import (
	"github.com/monaco/monaco/apps/backend/internal/platform/chain"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
	"github.com/monaco/monaco/apps/backend/internal/testkit/fakes"
)

const PrivyAppID = "verify-app"

func Backend(base string) []string {
	return append([]string{
		"MONACO_JUPITER_SWAP_BASE_URL=" + base + "/jupiter/swap/v2",
		"MONACO_JUPITER_PRICE_BASE_URL=" + base + "/jupiter/price/v3",
		"MONACO_JUPITER_RATE_LIMIT=10000",
		"XSTOCKS_BASE_URL=" + base + "/xstocks",
		"TESSERA_API_BASE_URL=" + base + "/tessera",
		"PRESTOCKS_API_BASE_URL=" + base + "/prestocks",
		"COINGECKO_BASE_URL=" + base + "/coingecko",
		"SOLANA_RPC_URL=" + base + "/rpc/",
		"SOLANA_USDC_MINT=" + string(testkit.USDCMint),
		"SUPABASE_URL=" + base,
		"SUPABASE_SERVICE_ROLE_KEY=verify-service-role",
		"POSTHOG_API_KEY=verify-posthog-key",
		"POSTHOG_HOST=" + base + "/posthog",
		"ABLY_API_KEY=verify.key:verify-ably-secret",
		"ABLY_REST_HOST=" + base + "/ably",
		"PRIVY_APP_ID=" + PrivyAppID,
		"PRIVY_APP_SECRET=verify-app-secret",
		"PRIVY_VERIFICATION_KEY=" + fakes.PrivyVerificationKey(),
		"PRIVY_BASE_URL=" + base + "/privy",
		"PRIVY_AUTHORIZATION_KEY_ID=" + fakes.PrivyAuthorizationKeyID,
		"PRIVY_AUTHORIZATION_PRIVATE_KEY=" + fakes.PrivyAuthorizationKeyConfig(),
		"RELAYER_PRIVATE_KEY=" + chain.EncodeBase58(fakes.FixtureKey("verify-relayer")),
		"APNS_BASE_URL=" + base + "/apns",
	}, testkit.APNsEnv()...)
}
