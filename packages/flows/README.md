# Flows

A flow is one thing Monaco does: what starts it, which command runs, what it emits, and every way it can end. Each flow has one file on each side, joined by `id`.

Run the check after any edit. It exits 1 and lists every problem.

    uv run packages/flows/check.py

Plain `python3` works too. The script has no dependencies.

## Format

Each file is tab-separated: one header line and one row. The file name is the id. Lists use `;`.

`backend/<id>.tsv`:

| Column | Contents |
| --- | --- |
| `id` | Digits, plus one lowercase letter for a sub-flow: `07`, `01a` |
| `flow` | The name, same as in the table below |
| `module` | The backend module that owns it |
| `trigger` | A route (`POST /v1/cabals`), `consumer:<event>`, `poller:<module>.<name>` or `ops:<Command>` |
| `command` | One command per trigger, in the same order |
| `events` | Events the flow emits, settlement included |
| `consumers` | Who reacts to those events: `module` or `module.name` |
| `outcomes` | `ok` first, then error codes, then `crash:<point>` for each crash a test must survive |
| `status` | `planned`, `built` (every outcome has a test) or `verified` (every outcome was driven against the real binaries) |

`app/<id>.tsv`:

| Column | Contents |
| --- | --- |
| `id` | The backend id |
| `screen` | The iOS screen that carries the flow, or `-` |
| `status` | `planned`, `built`, `verified`, or `none` when the flow has no iOS screen |

To add a flow, take the next free id, add both files, and add a row to the table. Never reuse a retired id.

A plain read has no flow. A read gets one when it carries rules of its own, such as the leaderboard.

Retired ids: 00 01b 01c 01d 10a 10b 19a 19b 21d 22a 22b 22c 22d 22e 22f 25 28 30 34 35 36 37 38

## Every flow

| Id | Flow | What happens | Journey |
| --- | --- | --- | --- |
| 01 | Sign in | Privy code sign-in creates the user and their Solana wallet. Nothing is stored per session. | Account |
| 01a | Set handle | Setting a handle finishes onboarding. It must be unique and not reserved. | Account |
| 01e | Delete account | Refused while the person holds shares or cash. Any cabal they created passes on as in Leave cabal. | Account |
| 02 | Create cabal | Creates the pot wallet, the rules and the join code. | Cabal |
| 03 | Invite by handle and decide requests | The creator invites by handle and approves requests. The invited person accepts or declines within 7 days. | Cabal |
| 04 | Leave cabal | A creator who leaves names a successor. With none named, the longest-standing member who is not suspended takes over. | Cabal |
| 05 | Crypto deposit | An RPC webhook reports that a wallet balance rose, and the chain read credits the deposit once. The poller is the backstop. | Money in |
| 06 | Card deposit | Tracks a Privy card purchase. The USDC itself is credited by Crypto deposit. | Money in |
| 07 | Fund cabal | Moves USDC from a person's cash into the pot and mints shares at the live price. | Money in |
| 08 | Bounce a direct transfer to a pot | USDC or a listed stock sent straight to a pot goes back to its sender. It never counts as pot value and never pauses the cabal. | Money in |
| 09 | Propose trade | A voter proposes to buy or sell an xStock, within the pot and the cabal's per-trade cap. | Trade |
| 10 | Vote and close | Voters say yes or no until close. While it is open, a member who has voted sees the yes and no totals; a member who has not voted sees only how many have voted. Each person's side shows after it closes. | Trade |
| 11 | Execute trade | Swaps through Jupiter on Solana, one trade at a time per cabal. The result is posted in the proposal thread. | Trade |
| 12 | Retry failed trade | Any member can rerun a failed trade with a fresh quote. | Trade |
| 13 | Withdraw proposal | The proposer takes it back before anyone else has voted. | Trade |
| 13a | Void proposal | An operator cancels a proposal that has no live swap. | Ops |
| 14 | Cash out | Sells the member's slice and pays what the sale raised, not the quoted value. Shares behind a sale that failed go back to the member. | Money out |
| 15 | Withdraw to address | Sends USDC to a Solana address after the person confirms that exact amount and address. | Money out |
| 18 | Prices | Samples every stock price. A big daily move becomes a feed post. | Pot |
| 19 | Value pots and rank | Saves each pot's value every minute, then refreshes the leaderboard view of percent returns. | Pot |
| 20 | Follow and unfollow | Follows shape the Following feed and the friends filter on the leaderboard. | Feed |
| 20a | Block and report | A block ends follows both ways and hides that person. A report covers a comment, chat message, person or cabal. | Feed |
| 21 | Comment on a post | Proposal threads and feed replies share one comments table with chat. Only members can comment on a proposal. | Feed |
| 21b | React to a post or a reply | A like is one fixed emoji, so likes and reactions are the same flow. | Feed |
| 22 | Chat | Members send text, reply in threads and see unread counts. Messages are comments, delivered live by Ably. | Chat |
| 23 | Profile edit | Changes the display name. | Account |
| 23a | Profile photo | Uploads a new photo. | Account |
| 24 | Push notifications | Registers the phone and sends each push once. Five kinds, each with its own switch: proposal opened, vote closing, trade done, money, replies and mentions. | Notifications |
| 26 | Pause and resume | An operator stops funding, trades and cash-outs for one cabal or for all of them. | Ops |
| 27 | Dead letters | An operator reruns or drops a delivery that kept failing. | Ops |
| 29 | Ban cabal | One operator bans a cabal. Its holdings are sold and every member is paid out. | Ops |
| 32 | Notification preferences | Five switches, one per push kind: proposal opened, vote closing, trade done, money, replies and mentions. | Notifications |
| 33 | Vote reminders | The vote-closing push, sent once to each voter who has not voted. | Notifications |
| 39 | App config | Tells the app its minimum version, so an old build asks for an update. | Ops |
| 40 | Refund landed fund transfer | An operator returns money that reached a pot but never became shares. | Ops |
| 41 | Join with a code | Shows the cabal, then joins it. An open cabal lets you in at once. A by-request cabal sends the creator a request. | Cabal |
| 42 | Edit cabal | The creator changes the name, picture or rules. Open proposals keep the voters and threshold they started with. | Cabal |
| 43 | Leaderboard | Cabals and People tabs rank by percent return, with the dollars made beside it, over 1H, 1D, 1W, 1M or ALL. People can be filtered to friends. Each cabal also ranks its own members the same way. | Leaderboard |
| 44 | Read the feed | Posts from every cabal, or only from the people you follow. Muted and blocked sources stay out. | Feed |
| 45 | Mute in the feed | Hides a kind of post, a cabal, a stock, a person or one post. | Feed |
| 46 | Moderate content | An operator closes a report and can remove the comment or chat message behind it. | Ops |
| 47 | Ban user | A banned person cannot propose, vote, fund or comment. They can still cash out and withdraw. | Ops |
| 48 | Force-resolve a stuck trade | An operator settles a swap that Jupiter and the chain disagree on. The command checks the chain first. | Ops |
| 49 | Sync the stock catalog | Reads the list of tradable stocks from the xStocks API. | Pot |
| 50 | Backfill price history | Loads old chart prices from CoinGecko once. Live samples extend them. | Ops |
