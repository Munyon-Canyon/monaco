# Monaco design system

[`system.html`](system.html) shows every colour, type size, control, state and gesture of the next Monaco look on one page. Download it and open it in Chrome: the parts are live, so you can press, drag, type and vote. Safari draws plainer glass. The Inter font loads from Google Fonts, so the first open needs a connection.

This is the approved target. The app has its colours, type, materials, buttons, cards, rows, chips, segmented control and labels. Charts, sheets, toasts, the keypad, voting, chat and screen layouts still follow [design.md](../../design.md).

## Change it

- **A colour, size, corner, shadow or material.** Edit `designs/tokens.json` and run `designs/build.sh`. That rewrites the Swift tokens and the CSS, then builds the pages. `just test mobile` fails when either is stale.
- **Inter** ships in the app as `InterVariable.ttf` from the official rsms/inter release 4.1, under the SIL Open Font License 1.1. The font and its licence are in `apps/mobile/Monaco/Resources/Inter/`. Symbols, share cards, the wordmark and wallet addresses stay on the system font.
- **Letter spacing** reaches the app for money figures. Line height reaches only the HTML.
- **A part.** Change it in `apps/mobile/Monaco/Design` and in `designs/system` in the same PR.
- **A screen's layout.** Edit `designs/layouts`. It is newer than `designs/app/screens`, which supplies the parts.

[build-plan.md](build-plan.md) says how the layouts go in the app, and `steps/` holds one file per step.

`system.html` here is a built copy of 3.8 MB, so two rebuilt copies always conflict. A screen PR changes only the sources in `designs/system`. Whoever merges the screen PRs rebuilds once after the last one and copies `designs/system/system.html` over this file.

The build needs Python 3, Node 22 and Xcode. It writes `designs/system/system.html`, `designs/app/app.html` and `designs/layouts/layouts.html`.

The page has two halves. **Primitives** are final. **Combined** shows primitives put together (proposal card, chat, receipt, leaderboard) and is an early draft of layout.

## Decisions

- Dark only.
- Orbs in amber, copper and green are background. They drift to a stop in the first 5 seconds after a screen opens. They never sit behind bare text, and their colours are not used on buttons.
- Controls, bars, sheets and toasts are glass lit from above. Cards are solid. Nothing you can press is flat, disabled controls included.
- A button has a thin edge under it and sinks onto that edge when pressed. Round glass buttons and hold to vote have no edge.
- A card goes only around something you act on or a key number. Lists sit straight on the page.
- A card never holds another card, and a sheet counts as a card.
- Corners have three sizes: 26 for a card, 14 inside a card, and fully round for controls. A sheet uses 49 and a pop-up uses 38. Small pictures scale down.
- An inside corner is the outside corner minus the gap between them.
- A balance is 40 pt with a label above it and small grey cents. An amount being typed is 52 pt.
- Labels are outlines with no fill. The result of a trade or transfer is a small badge on its picture.
- A cabal's row shows a small chart of its week.
- The tab bar has Home, Cabals, Markets and Profile, with a round Propose button beside it. Feed is the second side of Home.
- Inter for text and numbers, with equal-width digits.
- Bright green means money went up. A button that retries failed money or a failed trade is red.
- The ribbon is the only chart. There are no candle charts.
- Allocation bar slices use each stock's brand colour, and cash is warm grey. The bar names the top five stocks and joins the rest into one striped slice, such as "4 others". The app stores stock logos but no colours yet.
- Vote and poll totals stay hidden until the person has voted.
- There is no "prices delayed" state.
- Motion has four speeds: press 0.16 s, change 0.25 s, move 0.4 s, and a spring for anything that follows a finger. Hold to vote takes 0.6 s.

## Long values

- A row cuts a long name with an ellipsis. It never cuts money, dates or badges.
- In "Rex replied", the name is cut and the verb stays.
- Toasts and notices wrap onto more lines.
- A proposal's reason shows in full, up to its 280 characters.
- A picture that fails to load shows the first letter of the name.

## Gestures

- Hold to vote cancels when the finger slides off the button. Only one button can be held at a time.
- A row swipe acts past 96 px or on an outward flick. A flick back cancels it, and so does an interruption by the system.
- Swiping left declines. A toast offers Undo for 5 seconds, and the app sends the decline only after the toast has gone.
- The sheet can be caught while it closes. Its dimming follows the same movement.
- A menu, sheet or pop-up takes no taps while it closes.
- With Reduce Motion on, sheets, menus and toasts fade and do not travel.

## Known conflicts with the current app

- `DelayedTag.swift` and the candle chart files are still in the app.
