# Step 10: Feed and posts

- **Screens:** `homefeed2` `thread` `compose` `peek` `nofeed`
- **State:** Done, except `compose`: the API cannot create a feed post.

## Parts to reuse

`docs/screens/feed.md` describes every state. Later steps can reuse these parts:

- `PostActionRow` is the heart, reply and share row, for a post or a reply. Other emoji show as chips under it.
- `PeekOverlay` with `peekOnHold` lifts a row with reactions above it and a menu under it. Present it in a clear `fullScreenCover` and run the chosen action after the cover has closed.
- `FeedTradeBox` is the trade on a post. `ProposalHero` draws its own copy of the same box; one shared part should replace both.
- `FeedPeople` with `FeedPeopleModel` is "Follow a few people".

## Not in the API

- Writing a feed post, polls in the feed, reposts, and reply counts, reposts or share on a single reply.
