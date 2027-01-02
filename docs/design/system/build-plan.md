# Build the new layouts in the app

Goal: every screen in the approved layouts exists in the iPhone app, built from the shared design parts.

Start here if you are picking this work up on another machine.

## Get set up

1. Check out the branch `logan/feat/new-layouts`. It holds the new look, the tab bar, Home and the start of the cabal screen. It includes `logan/feat/design-system`.
2. Set up the repo as [README.md](https://github.com/Munyon-Canyon/monaco/blob/staging/README.md) says. `.env.keys` and the Privy config are not in git. Get them from Logan.
3. The newest code commit is unfinished work on step 4, so the app does not compile. The last commit that built and passed its tests is `fcc87cd5a`.
4. Build the pages with `sh designs/build.sh` (Python 3, Node 22, Xcode), or open [`../layouts/layouts.html`](../layouts/layouts.html), a built copy.
5. Read [README.md](README.md) for the design rules, then [handoff.md](handoff.md) for the state of each step and the traps already met.

## Where the target is

- `designs/layouts/layouts.html` is the exact target: 61 screens you can tap. Each has an id, such as `portfolio`, and a caption that says how it works.
- `designs/layouts/frames/<section>-<id>.html` is one small file per screen. Read sizes there and in `layouts.css`. Do not guess from a picture.
- The sources are `screens.py`, `more.py` and `round2.py` to `round7.py`. A later round replaces an earlier one.
- `node designs/layouts/check/check.mjs` checks the page's layout. `use.mjs` checks its controls. `shoot.mjs <folder> <id,id>` takes pictures. They use one headless Chrome.
- [docs/design.md](../../design.md) describes the older look. The design system wins where they disagree. The accessibility rules there still hold.

## Steps

Finish, look at and commit each step before the next. [handoff.md](handoff.md) says what is left in steps 4 and 5.

| Step | Screens | Ids | State |
|---|---|---|---|
| 1 | Lighter carved boxes | | Done |
| 2 | Tab bar with the green plus | `fan` | Done. The plus opens the propose flow |
| 3 | Home | `homefeed` `homefeed2` `newuser` | Done |
| 4 | A cabal | `portfolio` `chatcards` `cabalabout` `members` `cabalmenu` `invite` `rules` `empty3` | Done |
| 5 | The proposal | `prop3` `voteword` `passed2` `notpassed` | Done on `logan/feat/layouts-proposal` |
| 6 | Propose a trade | `pstock` `pamount2` `why` | To do |
| 7 | Cabals, leaderboard, joining | `cabalscov` `leaders` `addcabal` `join` `joinlook` `newcabal` | Done. Join takes an invite link, because the API has no codes |
| 8 | Markets and a stock | `mk3` `results` `nomatch` `stock4` `stockabout` | Done on `logan/feat/layouts-markets` |
| 9 | Profiles | `profx` `person3` `followers` `race` | Done on `logan/feat/layouts-profile`. No race lines, no chart on another person: the API has no history for other people |
| 10 | Feed and posts | `homefeed2` `thread` `compose` `peek` `nofeed` | Done, except `compose`: the API cannot create a feed post |
| 11 | Money | `deposit` `fund` `cashout` `withdraw` `history` `receipt` `moneyfail` | Done on `logan/feat/layouts-money` |
| 12 | Sign-up | `welcome` `phone` `code` `name` `askpush` | Done on `logan/feat/layouts-signup` |
| 13 | Notifications, settings, loading, offline | `notifs` `lock` `notifset` `settings2` `loading` `offline` | Done on `logan/feat/layouts-settings-states`. The feed still has to show the offline row |

Steps 6 to 13 can change order. Each needs only steps 1 and 2.

Do not build these without asking Logan: `dm`, `refcode`, `refer`, `taste` and `people`. They depend on features that are cut from the first version. Many captions say "After MVP" on feed and follow screens. That label is out of date: Logan decided on 2027-01-01 to keep the feed, follows and the friends board.

## Rules

- Use or extend the `Monaco*` parts in `apps/mobile/Monaco/Design`. Add no second library. Write no colour or size into a screen.
- Something used on two screens becomes a shared part. When a part's look changes, change its HTML twin in `designs/system` in the same commit.
- Colours, sizes and materials come from `designs/tokens.json`. Run `designs/build.sh` after an edit.
- Show real data only. If the API lacks something, leave that element out and list it. Never invent a number. Make no backend change in this work.
- Keep money rules and product rules as they are. Do not delete features.
- Keep text on screens short. Put no card inside a card. Support Reduce Motion and Dynamic Type.
- The commit check rejects new comments in Swift. It runs SwiftLint through Docker, so start Docker first.
- Look at every state in the simulator, beside its frame at the same width, before you call a screen done.
- Run one Xcode build at a time.

## Decided by Logan, 2027-01-01

- **Vote totals.** A person sees the totals once they have voted, as the layouts show. Before that they see only how many people have voted.
- **Where this goes.** Build these screens in the current app, on this branch. Do not build them on the `mvp` branch.
- **Inter.** The app uses the Inter font, because the screens are drawn in it.

## Shipping

Work on the branch and commit one step at a time. Ask Logan before you open a pull request or merge.
