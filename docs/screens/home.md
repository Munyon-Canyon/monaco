# Home


v5 frames: `docs/design/v5/screens/02-home-dark.png` (the greeting over the figure) and `docs/design/v5/screens/02-home-empty.png` (first-use Home).

F frames: [02-home-dark](../design/f/screens/02-home-dark.png), [02-home-empty](../design/f/screens/02-home-empty.png), [02-home-light](../design/f/screens/02-home-light.png), [02-home-scrolled](../design/f/screens/02-home-scrolled.png), [04b-hold-1-pick](../design/f/screens/04b-hold-1-pick.png), [04b-hold-2-holding](../design/f/screens/04b-hold-2-holding.png), [04b-hold-3-committed](../design/f/screens/04b-hold-3-committed.png), [12-toast](../design/f/screens/12-toast.png).

Home has two sides, switched in the bar or by swiping: Portfolio (this screen) and Feed (`FeedView`). The bar holds the viewer's avatar (opens the Profile tab), the switch (`home-side-portfolio`, `home-side-feed`) and the bell (`ActivityFeedRoute`). Pull to refresh. Refreshes on the hints its slots name.

| Order | Slot | Shows |
| --- | --- | --- |
| 1 | `HomeFigureSlot` | "Everything you have" over net worth (`net_worth_micros` of `GET /v1/me/portfolio`), cents in the secondary colour (`home-portfolio-total`); the two open `BalancesRoute`. Under it the selected range's change from `GET /v1/me/pnl-history` (`home-portfolio-chip`), which VoiceOver reads with its range. First use shows the cash alone, or nothing when there is none |
| 2 | `HomeChartSlot` | The ribbon chart (`MonacoRibbonChart`, hold to scrub) and the range track 1H to All, default 1M. Loading: a skeleton of the same size. Hidden for first use |
| 3 | `HomeBalanceSlot` | Deposit (`home-add-money-link`) and Withdraw (`home-withdraw-link`), then the arriving, pending and balance retry lines when they apply. Deposit is grey for first use. Hidden when there is no cabal and no cash |
| 4 | `HomeFirstUseSlot` | First use only (`home-cabals-empty`): the cover picture, "Trade with your friends.", Start a cabal (`home-first-use-start`) and Join a cabal (`home-first-use-join`, opens `JoinLinkSheet`) |
| 5 | `HomePendingVotesSlot` | One card per vote that waits for the viewer, up to three, then "All N votes" (`PendingVotesRoute`). The card and its Vote button open `ProposalRoute`. No tallies |
| 6 | `HomeStocksSlot` | "Held by your cabals": the first four rows of `GET /v1/me/held`, each a cabal's whole holding. "See all" opens the Markets tab. Hidden when empty |
| 7 | `HomeCabalsSlot` | "Your cabals": a row per cabal with the viewer's share in dollars, the cabal's week as a mini chart, and the gain in dollars and percent. Invitations follow. "See all" opens the Cabals tab |

The market updates block and the onboarding nudge are not on Home; Profile keeps the nudge. Harness: `-MonacoHomeSample <fReady|fReadyLight|fScrolled|feedSide|plus>` (the F fixture account, `home-f-ready`, `home-f-ready-light`, `home-f-scrolled`).

## Where it leads

```text
Home ──┬─ avatar button ───────────────▶ Profile tab
       ├─ bell ────────────────────────▶ ActivityFeedRoute
       ├─ Net worth / Cash ────────────▶ BalancesRoute
       ├─ Deposit ─────────────────────▶ Deposit half sheet
       ├─ Proposals card ──────────────▶ ProposalRoute
       ├─ Proposals "See all" ─────────▶ PendingVotesRoute
       ├─ Your cabals card ────────────▶ CabalRoute
       ├─ Leaderboard row ─────────────▶ CabalRoute | UserProfileRoute
       ├─ Leaderboard "View all" ──────▶ LeaderboardRoute
       └─ Market updates row ──────────▶ AssetRoute
```
