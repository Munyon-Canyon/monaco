# Social

**Social owns everything people say and who they watch: chat, comments, the feed, reactions, follows, mutes and reports.** It runs blocks too, but the `user_blocks` rows belong to identity (DB3). Chat messages, proposal comments and feed replies are rows in one `comments` table (SOC1). Live chat delivery uses Ably (SOC3). Module shape and import rules are in [identity.md](identity.md#every-module-has-the-same-shape).

## Tables

- **`feed_items`.** One row per post. `kind` is proposal, trade, price_move, cabal_created, member_joined, reply or threshold. A ref kind and ref id point at the thing it shows; `cabal_id`, `actor_id` and `asset_id` are set where they apply, for filtering. Written only by the `social.feed` consumers. A proposal's item is updated in place as its status moves; it is not reposted.
- **`comments`.** `thread_kind` is cabal_chat, proposal or feed. A cabal chat row has `cabal_id` and no feed item. A proposal or feed row has `feed_item_id`, and a proposal row also has `cabal_id`. A CHECK ties the columns to the kind. One level of replies through `parent_id`. `author_kind` user or system; a system row carries `system_outcome`, unique on `(feed_item_id, system_outcome)`, so a replayed event writes nothing (SOC2). `reply_to_user_id` and the mentioned user ids feed the reply and mention pushes (NOT3). Body 1 to 2000 characters. Soft delete with `deleted_by_kind` author or admin.
- **`reactions`.** One row per person per target per emoji. The target is a comment or a feed item, one foreign key each, exactly one set. A like is the fixed `heart` emoji.
- **`follows`.** Follower, followee, `source` (profile, cabal, feed, suggested). Primary key on the pair.
- **`mutes`.** Who muted, and one of: a feed item kind, a cabal, an asset, a person, one feed item.
- **`reports`.** Reporter, target (a comment, a person or a cabal; a chat message is a comment), reason, `status` open or resolved, `resolved_by`, `resolution`.

## Flows

### 20 Follow and unfollow

- **Commands.** `POST /v1/users/{id}/follow` runs `Follow`. `DELETE /v1/users/{id}/follow` runs `Unfollow`.
- **Rules.** Not yourself (`CannotFollowSelf`), a person who exists (`UserNotFound`) and is not banned (`UserBanned`), no block either way (`FollowBlocked`). Insert with `ON CONFLICT DO NOTHING`; the event is written only when a row was inserted or deleted.
- **Emits.** `follow.created`, `follow.removed`. Consumed by ops `analytics`.
- **Writes.** `follows`, `events`.
- **Money.** None. Follows shape the Following feed (flow 44) and the friends filter on the people board (flow 43).

### 20a Block and report

- **Commands.** `POST /v1/users/{id}/block` runs `BlockUser`. `DELETE /v1/users/{id}/block` runs `UnblockUser`. `POST /v1/reports` runs `CreateReport`.
- **Block.** Not yourself (`CannotBlockSelf`), a person who exists (`UserNotFound`). One transaction: insert the block through `identity/contract.Blocks`, delete follows in both directions, write `block.created` and one `follow.removed` per deleted follow. A block hides the other person's posts, comments and chat messages from the blocker, and the blocker's from them, in every read. It stops follows, invites (cabal checks `identity/contract.Blocks`) and pushes between the two.
- **Report.** The target must exist (`ReportTargetNotFound`). Rate limited per reporter (`RateLimited`).
- **Emits.** `block.created`, `block.removed`, `follow.removed`, `report.created`. Consumed by `social.report_alert`.
- **Writes.** `user_blocks` (through identity), `follows`, `reports`, `events`.
- **Money.** None.

### 21 Comment on a post

- **Commands.** `POST /v1/feed/{id}/comments` runs `CreateComment`. `DELETE /v1/feed/comments/{comment_id}` runs `DeleteComment`.
- **Rules.** The feed item exists (`FeedItemNotFound`). On a proposal item, only members of its cabal may comment (`CommentMembersOnly`, `cabal/contract.Members`). A reply's parent must sit on the same feed item (`CommentParentMismatch`). Banned people cannot comment (`Unauthorized`, `identity/contract.Users.Standing`). Body rules (`InvalidInput`), rate limit (`RateLimited`). Delete is author only (`CommentNotAuthor`, `CommentNotFound`) and soft.
- **Emits.** `comment.created`, `comment.deleted`. Consumed by `notify` (reply and mention pushes), ops `analytics`.
- **Writes.** `comments`, `events`.
- **Money.** None.

### 21b React to a post or a reply

- **Commands.** `PUT` and `DELETE /v1/feed/{id}/reactions/{emoji}` run `ReactFeedItem` and `UnreactFeedItem`. `PUT` and `DELETE /v1/feed/comments/{comment_id}/reactions/{emoji}` run `ReactComment` and `UnreactComment`.
- **Rules.** The emoji is in the fixed set (`InvalidInput`). The target exists (`FeedItemNotFound`, `CommentNotFound`). `PUT` and `DELETE` are idempotent by the primary key. Rate limited (`RateLimited`).
- **Emits.** `reaction.added`, `reaction.removed`. No consumer.
- **Writes.** `reactions`, `events`.
- **Money.** None.

### 22 Chat

- **Commands.** `POST /v1/cabals/{id}/messages` runs `PostChatMessage`. `DELETE /v1/cabals/{id}/messages/{message_id}` runs `DeleteChatMessage`. `POST /v1/cabals/{id}/chat/seen` runs `MarkChatSeen`.
- **Rules.** Signed in and not banned (`Unauthorized`, `identity/contract.Users.Standing`). Members only (`NotCabalMember`). A reply's parent exists in this cabal's chat (`ChatParentNotFound`) and is not itself a reply (`ChatParentIsReply`). Body rules (`ChatBodyInvalid`). Delete is author only (`ChatMessageNotFound`, `ChatMessageNotOwned`). Seen moves `cabal_members.last_seen_at` forward through `cabal/contract.Members.MarkSeen`; unread counts are comments newer than it.
- **Live delivery.** After commit, the `social.realtime` consumer publishes the message to the cabal's Ably channel. Apps dedupe by message id and refetch on reconnect, so a lost publish costs a refresh, not a message. Ably tokens are issued per request with the person's current cabal channels, and `social.realtime_revoke` revokes them when a person leaves or is deleted.
- **Emits.** `chat.message_posted`. Consumed by `notify` (mention and thread-reply pushes) and `social.realtime`.
- **Writes.** `comments`, `cabal_members.last_seen_at` (through cabal), `events`.
- **Money.** None.

### 44 Read the feed

- **Query.** `GET /v1/feed` runs `ReadFeed`. Tab `all` or `following`, keyset cursor on `(created_at, id)`.
- **Rules.** `all` shows posts from every cabal. `following` keeps posts whose actor the viewer follows. Both drop muted targets, blocked people both ways, and banned cabals. A proposal card's vote tally comes from `governance/contract.Proposals.Card`, so it follows GOV4 for the viewer.
- **Emits.** None. **Writes.** None.
- **Money.** None. Trade and pot figures in cards are read from the item's ref at read time, never stored as copies.

### 45 Mute in the feed

- **Commands.** `PUT /v1/me/feed-mutes` runs `MuteFeedTarget`. `DELETE /v1/me/feed-mutes/{target_type}/{target_id}` runs `UnmuteFeedTarget`.
- **Rules.** The target type is one of the five (`InvalidInput`). Idempotent by the unique key. Rate limited (`RateLimited`).
- **Emits.** None. **Writes.** `mutes`.
- **Money.** None.

### 46 Moderate content

- **Commands.** `POST /v1/admin/reports/{id}/resolve` runs `ResolveReport`. `DELETE /v1/admin/comments/{comment_id}` runs `RemoveComment`. Admin only, reason required (`ReasonRequired`, `AdminForbidden`).
- **Rules.** Resolve closes an open report (`ReportNotFound`) and may remove the comment behind it in the same transaction. Remove soft-deletes a comment or chat message with `deleted_by_kind = admin` (`CommentNotFound`). The open list is a plain admin read (SOC4).
- **Emits.** `comment.deleted`, `admin.action`. Consumed by ops `admin.audit`.
- **Writes.** `reports`, `comments`, `events`.
- **Money.** None.

## Consumers

- **`social.feed`.** Writes and updates `feed_items` from `cabal.created`, `cabal.member_joined` (`joined`), `proposal.created`, `vote.cast` (bumps the card's updated time), `proposal.passed`, `proposal.failed`, `proposal.expired`, `proposal.withdrawn`, `proposal.voided`, `trade.confirmed`, `trade.failed`, `proposal.executed`, `proposal.execution_blocked`, `asset.price_moved`, `cabal.banned` (hides the cabal's items) and `user.profile_updated` (refreshes the actor name on the person's items). Each write is an upsert keyed on its ref, so a replay is a no-op.
- **`social.thread`.** Writes the SOC2 system reply in a proposal's thread on `proposal.failed`, `proposal.expired`, `trade.confirmed` and `trade.failed`. It upserts the proposal's feed item by ref before writing, so it does not depend on `social.feed` running first.
- **`social.realtime`.** Publishes chat messages to Ably.
- **`social.realtime_revoke`.** Revokes Ably access on `user.deleted` and `cabal.member_left`.
- **`social.report_alert`.** Logs each new report with its target as structured fields and counts open reports in a metric that Grafana alerts on (OPS3).

## Contract

- **Events.** `follow.created`, `follow.removed`, `block.created`, `block.removed`, `report.created`, `comment.created`, `comment.deleted`, `reaction.added`, `reaction.removed`, `chat.message_posted`.
- **`Follows`.** `Following(user)`, used by ranking's friends filter.
- **Imports.** Platform, `identity/contract` (including `Blocks`), `cabal/contract`, `governance/contract`, `trading/contract` (trade events), `market/contract` (price events). `admin.action` uses `platform/events.AdminAction`.
