# Monaco design system

[`system.html`](system.html) shows every colour, type size, control, state and gesture of the next Monaco look on one page. Download it and open it in Chrome: the parts are live, so you can press, drag, type and vote. Safari draws plainer glass. The Inter font loads from Google Fonts, so the first open needs a connection.

This is the approved target, not the app as it is today. No Swift has been written for it. Until that work starts, [design.md](../../design.md) stays the rule set for the iOS app.

The page has two halves. **Primitives** are final. **Combined** shows primitives put together (proposal card, chat, receipt, leaderboard) and is an early draft of layout.

## Decisions

- Dark only.
- Orbs in amber, copper and green are background. They never sit behind bare text, and their colours are not used on buttons.
- Controls, bars, sheets and toasts are glass lit from above. Cards are solid. Nothing you can press is flat, disabled controls included.
- An inside corner is the outside corner minus the gap between them.
- Inter for text and numbers, with equal-width digits.
- Bright green means money went up. A button that retries failed money or a failed trade is red.
- The ribbon is the only chart. There are no candle charts.
- Allocation bar slices use each stock's brand colour, and cash is warm grey. The app stores stock logos but no colours yet.
- Vote and poll totals stay hidden until the person has voted.
- There is no "prices delayed" state.
- Motion has four speeds: press 0.16 s, change 0.25 s, move 0.4 s, and a spring for anything that follows a finger. Hold to vote takes 0.6 s.

## Known conflicts with the current app

- `RepoRulesGradientTests.swift` fails on any SwiftUI gradient, and this design uses them.
- `DelayedTag.swift` and the candle chart files are still in the app.
