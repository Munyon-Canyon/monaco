import MonacoAPI
import MonacoCore
import SwiftUI

enum ReplyControlAction: Equatable {
    case openProposal(proposalID: String, focus: ProposalFocus)
    case presentSheet
    case openPost(itemID: String)

    static func shownCount(for item: Components.Schemas.FeedItem) -> Int {
        item.kind == "reply" ? 0 : Int(item.replyCount)
    }

    static func action(for item: Components.Schemas.FeedItem) -> ReplyControlAction {
        switch FeedDestination.destination(for: item) {
        case .proposal(let proposalID):
            return .openProposal(
                proposalID: proposalID, focus: item.kind == "reply" ? .reply(commentID: item.refId) : .replies)
        case .post(let itemID):
            return item.canReply ? .presentSheet : .openPost(itemID: itemID)
        }
    }
}

struct PostReactionsSlot: View {
    let item: Components.Schemas.FeedItem
    let model: FeedModel
    let onReply: () -> Void

    var body: some View {
        PostActionRow(
            target: .feedItem(item.id), reactions: model.reactions(for: item),
            replyCount: ReplyControlAction.shownCount(for: item), replyIdentifier: "feed-reply-\(item.id)",
            onToggle: { emoji in Task { await model.react(emoji, on: item) } }, onReply: onReply,
            share: {
                FeedShareButton(item: item) { PostActionLabel(icon: .share) }
                    .accessibilityLabel("Share")
                    .accessibilityIdentifier("feed-share-\(item.id)")
            }
        )
    }
}
