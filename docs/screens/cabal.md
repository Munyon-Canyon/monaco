# Cabal screen (`CabalRoute`)

F frames: [03-cabal-empty](../design/f/screens/03-cabal-empty.png), [03-cabal-members-all](../design/f/screens/03-cabal-members-all.png), [03-cabal-members-scrolled](../design/f/screens/03-cabal-members-scrolled.png), [03-cabal-members](../design/f/screens/03-cabal-members.png), [03-cabal-rules-scrolled](../design/f/screens/03-cabal-rules-scrolled.png), [03-cabal-rules-sides](../design/f/screens/03-cabal-rules-sides.png), [03-cabal-rules](../design/f/screens/03-cabal-rules.png), [03-cabal-treasury-light](../design/f/screens/03-cabal-treasury-light.png), [03-cabal-treasury-scrolled](../design/f/screens/03-cabal-treasury-scrolled.png), [03-cabal-treasury](../design/f/screens/03-cabal-treasury.png).

Layouts frames: `portfolio`, `chatcards`, `cabalabout`, `members`, `cabalmenu`, `invite`, `rules` and `empty3` in `designs/layouts`.

Toolbar: the system back button, the cabal name once the header name scrolls under the bar, and one round on the right, "···" (`cabal-more-button`, "More"). Members only; a non-member gets the [Public cabal](public-cabal.md) screen. While loading: a banner, crest and name skeleton, then the treasury figure and chart skeletons. Load error: the full-screen "Couldn't load this view" with "Try again" (`cabal-failed`). Dark only.

The page is the header and then three underlined tabs. `CabalRoute(id:tab:)` opens the page on a tab (`CabalTab`, MonacoCore): every `CabalRoute(id:)` opens Portfolio. A chat push opens Chat, and switches an open page of that cabal to Chat instead of adding a screen.

| Order | Slot | Shows |
| --- | --- | --- |
| 1 | `CabalHeaderSlot` | The cover as a 170 pt banner under the bar (`CabalCover` `.banner`), the 72 pt crest ringed in the canvas colour, the name and "8 members" (`cabal-member-count`). A cabal with no money yet shows a tall 300 pt cover that fades out and a centred name instead. The creator taps the cover to change the picture |
| 2 | `CabalClosedSlot` | The notice when Monaco closed the cabal |
| 3 | `CabalPauseSlot` | The notice while the cabal is paused |
| 4 | `CabalJoinSlot` | Join requests for the creator; the join buttons for a non-member |
| 5 | `CabalTabs` | Underlined tabs **Portfolio**, **Chat** and **About** (`cabal-tab-<tab>`, `MonacoUnderlineTabs`), with a dot on Chat for unread messages. They pin under the bar. A closed cabal has no Chat. A brand new cabal where the viewer is alone shows no tabs on Portfolio |

| Tab | Slots |
| --- | --- |
| Portfolio | `CabalEmptySlot`: the four setup steps (`MonacoStepList`, `cabal-setup`) with one compact button on the current step (Invite, Fund, or Propose for a member who can propose). Then, once there is money, `CabalPotSlot`: "Treasury" with the pot (`cabal-pot-value`, opens Treasury history), the change over the range ("+$900.00 · 4.7%", `cabal-pot-move`) and the nav chart with range chips (`cabal-treasury-chart`), or "No positions yet" on a flat line. `CabalActionsSlot`: the viewer's stake card with their face, whole dollars and "35% yours", "Cash out" when they hold a share and "Fund". `CabalProposalsSlot`: open votes as rows with a Vote button until the viewer votes, then a chevron. `CabalTreasuryTabSlot`: "Holdings", one row per stock that opens `CabalHoldingRoute`, then "Cash". `CabalTradesSlot`: "Trades" with "See all" (Treasury history) and the last five closed trades with a done or failed badge on the stock mark. `CabalStartersSlot` while a funded cabal has no proposal |
| Chat | The cabal chat. Vote cards in the chat show only how many voted until the viewer votes; poll options show their counts once the viewer has picked one or the poll closed |
| About | `CabalMembersSlot`: "Members" with "Invite", the first four members with a crown on the creator, and "View all N" (`cabal-members-see-all`, opens Members, where each row's menu holds the voter and admin actions). `CabalRulesFactsSlot`: "Rules" with "Edit" (opens the Rules page) and To pass, Votes stay open, Who votes and Started |

**The ··· menu** (`cabal-more-button`) holds Invite (`cabal-more-invite`, the invite sheet), Rules (`cabal-more-rules`), Edit name and picture (creator only), Share (`cabal-share-button`, the system share sheet), Treasury address, Report (not for the creator) and Leave cabal, last and destructive. A closed cabal drops Invite and Share. A non-member sees only Report.

The cabal description and per-trade vote totals are not in the API, so the page shows neither.

**Invite to cabal sheet** (`CabalInviteSheet`). Opens from the chat details sheet ("Invite to this cabal"). A half sheet titled "Invite to {cabal}" with three rounds: the QR toggle (`cabal-invite-qr-toggle`), the settings gear (`cabal-invite-settings`, admins only: "Invite by handle" and "Joining: Open / By request") and close. The card (`cabal-invite-link`) previews what the invitee lands on: the cover, the crest, "{n} members · {treasury} treasury", "{name} invited you" with four member faces and "+N", and the open proposal with how many have voted and never the split (`cabal-invite-proposal`). The QR toggle flips the card to a QR code of the link (`cabal-invite-qr`) and "Scan to join {cabal}". Docked "Share" (`share-card-share`, the system share sheet with the card as the preview image) and "Copy link" (`share-card-copy`, toast "Link copied."). The link is the member's own referral link with the cabal, `https://monacolabs.xyz/r/<code>?c=<cabal_id>`. The invitee side of the sheet reads "You’re invited", "Request sent" or "Invitation unavailable".

**System share (cabal, profile, feed).** Every Share button (the cabal toolbar and hero disc, the cabal cover disc on Home and Profile, the Profile identity round and a feed item) opens the iOS share sheet directly, with no Monaco sheet before it, at a half-height detent. The button shows a spinner while the app loads the card data and the invite link. The sheet gets one link: the sharer's invite link (`/r/<code>`), or the website link when the invite link is not available. The preview is the 4:5 card, a dark image of the all-time gain and return, the gain curve, three stats and the sharer's invite link, drawn by `ShareCardRenderer`; a feed item has no card and previews its headline. If the card data cannot load, the toast "Couldn’t open sharing. Try again." shows and nothing opens.

## Where it leads

```text
CabalRoute ─┬─ non-member ──▶ Public cabal (join, request, accept an invite)
            ├─ tabs Treasury | Rules | Members | Voters (CabalRoute tab:)
            ├─ ···  ──┬─ Chat ──▶ ChatRoute
            │         ├─ Edit name and picture ──▶ Cabal settings (creator)
            │         ├─ Treasury address ──▶ sheet
            │         └─ Leave cabal ──▶ sheet with the confirm dialog
            ├─ share ──▶ iOS system share sheet (cabal card preview and invite link), members only
            ├─ Fund this cabal ─▶ FundRoute
            ├─ Propose ────▶ action sheet ──▶ ProposeRoute ──▶ Buy | Sell ──▶ Amount ──▶ Review sheet
            ├─ Cash out ───▶ CashOutRoute
            ├─ Chat preview ▶ ChatRoute
            ├─ proposal ───▶ ProposalRoute
            ├─ holding ────▶ CabalHoldingRoute
            ├─ Cash row ───▶ GroupCashRoute
            └─ activity row ▶ TransactionRoute
```
