import MonacoCore
import SwiftUI

struct AssetDiscussion: View {
    let model: AssetDiscussionModel

    var body: some View {
        let posts = model.posts.items
        LazyVStack(alignment: .leading, spacing: 0) {
            ForEach(posts) { post in
                AssetPostRow(post: post, isLast: post.id == posts.last?.id)
                    .onAppear {
                        guard post.id == posts.last?.id else { return }
                        Task { await model.posts.loadMore() }
                    }
            }
            footer(isEmpty: posts.isEmpty)
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("asset-discussion")
    }

    @ViewBuilder private func footer(isEmpty: Bool) -> some View {
        switch model.posts.phase {
        case .failed:
            MonacoErrorRow(thing: "the discussion", identifier: "asset-discussion-failed") {
                Task { await model.retry() }
            }
        case .exhausted where isEmpty:
            EmptyState(
                title: "No one has posted yet", message: "Reasons and replies about this stock show here.",
                systemImage: MonacoIcon.chat.symbol
            )
            .accessibilityIdentifier("asset-discussion-empty")
        case .idle where isEmpty, .loadingFirst where isEmpty:
            MonacoRowSkeleton(rows: 3, markShape: .circle, hasTrailing: false)
                .accessibilityIdentifier("asset-discussion-loading")
        case .loadingMore:
            MonacoRowSkeleton(rows: 1, markShape: .circle, hasTrailing: false)
        case .idle, .loadingFirst, .exhausted:
            EmptyView()
        }
    }
}

private struct AssetPostRow: View {
    let post: AssetPost
    let isLast: Bool

    private static let actionHeight: CGFloat = 44

    var body: some View {
        NavigationLink(value: post.destination.route) {
            HStack(alignment: .top, spacing: MonacoTheme.Space.sm) {
                MonacoAvatar(
                    photoURL: post.photoURL, displayName: post.authorName, size: CommentThreadLayout.avatarSize,
                    seed: post.authorID)
                VStack(alignment: .leading, spacing: 0) {
                    byline
                    Text(post.body)
                        .font(MonacoTheme.Typo.body)
                        .foregroundStyle(MonacoTheme.primaryText)
                        .multilineTextAlignment(.leading)
                        .fixedSize(horizontal: false, vertical: true)
                    Label("\(post.replyCount)", systemImage: MonacoIcon.chat.symbol)
                        .font(MonacoTheme.Typo.body.monospacedDigit())
                        .foregroundStyle(MonacoTheme.secondaryText)
                        .frame(minHeight: Self.actionHeight)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            .padding(.top, CommentThreadLayout.rowPadding)
            .padding(.bottom, MonacoTheme.Space.xs)
            .overlay(alignment: .bottom) { if !isLast { MonacoRule() } }
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .contentShape(Rectangle())
        }
        .buttonStyle(.monacoPlain)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(post.authorName), \(post.context). \(post.body)")
        .accessibilityValue(post.replyCount == 1 ? "1 reply" : "\(post.replyCount) replies")
        .accessibilityAddTraits(.isButton)
        .accessibilityIdentifier("asset-post-\(post.id)")
    }

    private var byline: some View {
        ViewThatFits(in: .horizontal) {
            HStack(alignment: .firstTextBaseline, spacing: MonacoTheme.Space.s) {
                name
                context
            }
            VStack(alignment: .leading, spacing: 0) {
                name
                context
            }
        }
    }

    private var name: some View {
        Text(post.authorName).font(MonacoTheme.Typo.headline).foregroundStyle(MonacoTheme.primaryText)
    }

    private var context: some View {
        Text(post.context).font(MonacoTheme.Typo.subhead).foregroundStyle(MonacoTheme.secondaryText)
    }
}
