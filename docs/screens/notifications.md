# Notifications (`ActivityFeedRoute`)

Drawing: `notifs` and `offline` in [layouts.html](../design/layouts/layouts.html).

Opens from the Home toolbar bell. A pushed screen titled "Notifications", with Back and a gear that opens `SettingsRoute`. `CatchUpModel` (`MonacoNotify`, flow 34) reads `getMyCatchUp(since: startOfLocalDay)` once and reloads on the `catch_up_changed` hint while visible.

One list, newest first, under "Today", "This week" and "Earlier". Each row is one sentence with the name in bold and the time at the end.

| Row | Left | Sentence | Right |
| --- | --- | --- | --- |
| A vote waiting | Who proposed it | "Mia wants to buy NVDA." | "Vote", which opens the hold sheet |
| Reply or mention | The person | "Mia replied: “…”", "Christelle mentioned you: “…”" | Nothing |
| Invite | The person | "Sam invited you to Quant Kids." | "Join", which joins and toasts "You're in Quant Kids." |
| Result | The cabal's crest | "Degens bought META.", "Tech Titans voted no on TSLA.", "Degens voted yes on META, but it didn't go through." | The stock's logo |

A tap opens the proposal, chat or feed item. A swipe to the right clears a row, which moves it under "Cleared today" with no actions. "One by one" on the first header opens the card view.

States. Loading: five row skeletons labelled "Loading notifications". Failed: "Couldn’t load this view" with "Try again". Caught up. Offline with rows on screen: the offline row ("You’re offline", "Showing 20 minutes ago", "Try again") sits above them. Harness: `-MonacoCatchUpSample <six|offline|loading|error|caughtUp|firstUse|deck>`; `-activityFeedHarness <x>` stays as an alias until #6589.
