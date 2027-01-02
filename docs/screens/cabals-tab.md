# Cabals tab

Drawings: `cabalscov` and `addcabal` in [layouts.html](../design/layouts/layouts.html).

The title "Cabals" sits in the page and folds into the bar on scroll. The round glass "+" in the bar (`cabals-new-button`, hidden under review) opens a fitted sheet "Add a cabal" with **Start a cabal** (`cabals-menu-start`, `CreateCabalRoute`) and **Join a cabal** (`cabals-menu-join`, `JoinCabalRoute`). The search field (`cabals-search-button`) opens `DiscoverCabalsRoute` with the keyboard up. Pull to refresh reloads the tab, the votes and the top cabals.

The tab reads `GET /v1/me/portfolio` (every active membership, funded or not, in the member's own order) and `GET /v1/me/cabal-invites`, once each, in `CabalsTabModel`. The vote counts and the tab badge come from Home's loader (`HomePendingVotesModel`, `HomeVoteNeeds`).

| Order | Slot | Shows |
| --- | --- | --- |
| 1 | `CabalsJoinSlot` | The title, the search field and the "+" |
| 2 | `CabalsGridSlot` | "My cabals" (`cabals-grid`): a row of picture cards (`CabalCoverCard`) that scrolls sideways. An invitation leads, reads "Invited" (`cabals-invited-<id>`) and opens its Accept and Decline sheet. A cabal (`cabals-tile-<id>`) shows up to three faces, its name, "8 members", your profit in whole dollars and the percent in green or red. A joined, unfunded cabal reads "Not funded". A cabal with votes waiting carries a red count. Hold a card for the actions menu, or drag it to reorder: a drop saves the order with `PUT /v1/me/cabals/order` and reverts with a toast on failure. VoiceOver reads each card as one element with the actions "Move earlier" and "Move later" |
| 3 | `CabalsTopSlot` | "Top cabals" (`cabals-top`) with "Leaderboard" (`cabals-top-leaderboard`, opens the cabals board on Month): the five cabals with the most profit this month (`GET /v1/leaderboards/cabals?range=1M&sort=pnl&limit=5`), each on a full-width card (`cabals-top-tile-<id>`). The board has no members, so the card reads them from `GET /v1/cabals/{id}`, once per cabal. Hidden when the board is empty or fails |

Loading shows two cards the size of loaded ones (`cabals-list-loading`, "Loading your cabals"). Failed: "Couldn't load this view" with "Try again" (`cabals-list-retry`); a failed refresh over cards shows the error toast. Empty (`cabals-list-empty`): "Your cabal starts here" / "Create a cabal or open a shared invitation." with "Create a cabal" and "Find a cabal" (restricted accounts read "Open a shared invitation to join a cabal." and get no action). The tab item's badge is the total of the votes waiting on you. Harness: `-MonacoCabalsTabSample -MonacoCabalsTabSampleScenario <fReady|fFew|fUnfunded|fMenu|fAdd|empty|cabalsLoading|cabalsUnavailable>`.

**Join a cabal** (`JoinCabalRoute`, `JoinCabalView`, drawing `join`). Title "Paste your invite link.", one carved field (`join-link-field`) with the system Paste button, and a docked "Join" (`join-link-submit`). The drawing asks for a six-letter code; invitations are links, because the API has no invite codes. A link that is not a Monaco cabal invitation shows "That isn't a cabal invite link." (`join-link-refused`); a good one opens through `DeepLinkRouter`. Harness: `-MonacoJoinCabalSample <empty|refused>`.

**Discover cabals** (`DiscoverCabalsRoute(query:)`, `DiscoverCabalsView`). Pushed from the search field or "Find a cabal" on the Cabals tab, with the nav title "Discover cabals" and the tab bar still showing. Large title "Find a cabal", then the search field "Search cabals" (`cabals-search-field`), prefilled from `query`. Results update after a short pause and replace everything below. Rows (`cabals-search-result-<id>`): tile, name, "3 members · Open" or "· Approval required", a chevron, and on the right "Join" (Open) or "Request" (Approval required) (`cabals-search-enter-<id>`), the warn badge "Request pending" (`cabals-search-requested`) or the badge "Joined" (`cabals-search-joined`). A row tap opens `CabalRoute`, which shows the public cabal to a non-member. While a request is pending, a warn notice "Your request to join <name> is pending." sits above the list. No match (`cabals-search-empty`): "No matching cabals" / "Try another name." Loading: a block and four row skeletons (`cabals-search-loading`). Failed: "Couldn't load this view" with "Try again" (`cabals-search-error`); join and request failures use the error toast. Empty query: the public cabal board's rows (tile, name, chevron) and the caption "Browsing every public cabal opens soon. Search by name to find more." (`cabals-browse-coming`), because the API has no list of every public cabal. Harness: `-MonacoDiscoverSample <results|requestPending|noResults|loading|error|browse>`.

**Start a cabal** (`CreateCabalRoute`, drawing `newcabal`). A 300 pt cover that fades into the page with "Change" (`create-cover-picker`; hold it for "Remove photo"), then the name, which you type in place (`create-group-name`, "Name your cabal"), with the problem under it (`create-group-name-problem`) for a name that is too short, too long or has line breaks. Then four rows, each a menu: "Who can join" (`create-rule-join`, "Open" preselected), "Who votes" (`create-rule-voters`), "To pass" (`create-rule-threshold`, "More than half" / "Everyone agrees") and "Votes stay open" (`create-rule-expiry`, "1 week" preselected). "People I pick" adds "Only you vote until you add people in Cabal settings." (`create-rule-voters-pick`). "Create" is docked (`create-group-submit`, "Creating…" while it runs, with every input disabled) and the tab bar is hidden.

Create takes no cover, so the photo uploads after the cabal exists. If that upload fails the cabal still opens, with the toast "Cabal created. The cover didn't upload. Add it from Cabal details." Create then opens `CabalRoute` with the toast "Cabal created.". A failed create keeps the form and shows "Couldn't create your cabal. Your choices are still here." (`create-group-failed`) plus the error toast. Harness: `-MonacoCreateCabalSample <ready|invalid|selectedVoters|creating|error>`.

## Where it leads

```text
Cabals ┬─ + ──▶ Start a cabal ──▶ create ──▶ CabalRoute
       │    └──▶ Join a cabal ──▶ JoinCabalRoute ──▶ invite landing
       ├─ search field | empty state "Find a cabal" ──▶ DiscoverCabalsRoute ──▶ CabalRoute
       ├─ "Leaderboard" ──▶ LeaderboardRoute ──▶ CabalRoute | UserProfileRoute
       ├─ card ──▶ CabalRoute
```
