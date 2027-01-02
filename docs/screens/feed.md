# Feed tab

Layouts: `homefeed2`, `nofeed` and `peek` in [layouts.html](../design/layouts/layouts.html), and `thread` for a post page.

The Feed is a side of the Home tab. Two chips sit on top, "For you" (`feed-scope-For you`) and "Following" (`feed-scope-Following`). A small filter menu at their right edge (`feed-filter`) holds "Your cabals", "Everyone" and "Muted" (`feed-muted-link`); while one of the first two is chosen its name shows beside the icon. Pull to refresh. The last five posts load the next page.

| Part | Shows |
| --- | --- |
| Post (`FeedPost`) | A 40 pt face, or the cabal's picture when the cabal is the one acting, then the name with "<cabal> · <age>", up to three lines of the person's words, and the trade box. Posts are split by a hairline. A tap opens `ProposalRoute` for a trade up for a vote, a reply to one or a cabal's result, and `FeedItemRoute` for the rest |
| Trade box (`FeedTradeBox`) | The logo, "Buy Nvidia" or "Sold Apple", and one line: "4h left to vote", "Voting closed", "Passed", "Didn’t pass", "Held 3 weeks", "Filled". "Half filled" and "Didn’t go through" use the warning colour. The dollar amount and the return in percent sit at the right when the API sends them. No vote counts: totals show only after you vote, on the proposal |
| Actions (`PostActionRow`) | Heart, reply with its count, share. All are uncoloured until you act; only your own like is filled and red. Other emoji reactions sit on a second line as chips |
| Hold a post (`PeekOverlay`) | The screen dims and the post lifts with the quick reactions above it and a menu under it: Like, Reply, Share, "Hide or mute", Report, Block. "Hide or mute" asks which one, and the toast has "Undo". Every menu row is also a VoiceOver action |

**Follow a few people** (`FeedPeople`). Shows when Following has no follows, and when For you has had nothing new for a week. Up to four people: this month's leaders with their return, and contacts who are on Monaco, each with Follow, then "Invite friends" (`feed-invite`). With a quiet For you it is followed by "From everyone" ("See all" picks Everyone) and "Earlier". With no posts at all the chips are hidden and the filter menu sits beside the title. Words come from `FeedPostFacts` and the people from `FeedPeopleModel`.

States. Loading is a skeleton of posts under the live chips. A filter with nothing in it: "Nothing here yet" / "Change the filter to see more." Error: "Couldn’t load this view" with "Try again". A page that fails to load under posts shows "Older updates couldn’t load. The items above are still here." with "Retry older updates", and no toast. The end of the list reads "You’re caught up". Offline with posts on screen: the offline row ("You’re offline", "Showing 20 minutes ago", "Try again") sits under the chips, and the feed reloads when the connection returns.

**Not in the API.** Writing a post, polls in the feed, reposts, and a reply count, repost or share on a single reply. The layouts draw them; the app leaves them out.

**Muted** (`FeedMutesRoute`). Title "Muted". One 72pt row per mute with an icon, its label and "Unmute". Empty: "Nothing muted" / "Press and hold a post in your feed to mute its cabal, stock or person. They'll show up here."

**Post (`PostScreen`, `FeedItemRoute`).** The page for any post that is not a proposal or a cabal's result: a member's buy or sale, a join, a quote. Proposals and cabal results open the Proposal screen instead. `FeedItemRoute(itemID:anchorCommentID:)` is the route, and the screen root keeps the id `feed-item-detail`.

| Part | Shows |
| --- | --- |
| Bar | Inline title "Post" with the back round |
| The post | A 48 pt face, the name over "<cabal> · <age>" (`post-author`, opens the profile or the cabal), and Follow (`post-follow`), which is hidden on your own post and until your follow state has loaded. Then the words at `Typo.lead`, the trade box with its chart when the API sends one, and the same actions as in the feed. Reply focuses the docked composer and opens no sheet |
| Replies | After a hairline, the rooted thread of `CommentThreadView` on the post's `thread_item_id`, with no header: folded answers ("View 1 reply"), quotes that jump, and heart and reply on each row. A row's own reply opens the "Reply to <name>" half sheet quoting it. Holding a row opens the same `PeekOverlay` |
| Composer | Docked: a round plus, a carved "Reply to <first name>" field with GIF inside it, and a send dome that is dim until there is text. "Sending…" while the comment posts, and "Your reply wasn’t sent. Your text is still here." after a failure |
| End of the page | The last reply rests 40 above the composer |

States.
- Ready: the table above.
- Loading: a skeleton under the bar, with the composer docked.
- Empty: no replies shows "No replies yet" / "Start the discussion.", composer kept.
- Unavailable: a post the viewer cannot read (404 or 403) shows "This update isn’t available" / "It may have been removed, or you may no longer have permission to view it." with "Back to feed", and no composer.
- Failed: any other failure shows "Couldn’t load this view" with "Try again". Replies that fail to load show "Couldn't load comments." with "Try again".
- Members-only line: when the viewer cannot reply (not a member of the cabal), "Only members of this cabal can comment." takes the composer's place.

Anchor. `FeedItemRoute(itemID:anchorCommentID:)` opens the page at that reply on first load: it expands the fold when the reply is a folded answer, scrolls to it and highlights it with the sunken fill for 1.2 s, with no sheet and no keyboard. When the reply is not on the first page the page loads forward, up to 10 pages; if the reply is still missing the page stays at the top and shows the toast "That reply was deleted." `CommentThreadView` and `CommentComposerBar` are shared with the Proposal screen. The Debug harness is `-feedPostHarness <ready|empty|replying|sending|failed|unavailable|logan|end>`, where `logan` is Logan's AAPL thread and `end` is that page scrolled to its end.

## Where it leads

```text
Feed ──┬─ item ──▶ ProposalRoute | TransactionRoute | AssetRoute | CabalRoute | FeedItemRoute
       └─ bell ──▶ ActivityFeedRoute
```
