import MonacoAPI
import MonacoCore
import SwiftUI
import UIKit

enum CommentThreadLayout {
    static let avatarSize: CGFloat = 40
    static let rowPadding: CGFloat = 14
    static let lineSpacing: CGFloat = 2
    static let actionRowBottom: CGFloat = 18
    static let railWidth: CGFloat = 2
    static let textLeading: CGFloat = MonacoTheme.Space.gutter + avatarSize + MonacoTheme.Space.sm
}

enum CommentRowMetrics {
    static let replyTarget: CGFloat = 44
    static let composerHeight: CGFloat = 50

    static func replyOverhang(lineHeight: CGFloat) -> CGFloat {
        max(0, (replyTarget - lineHeight) / 2)
    }

    static func nameSlop(overhang: CGFloat) -> CGFloat {
        overhang > 0 ? 0 : MonacoTheme.Space.s
    }
}

struct CommentRow: View {
    let row: CommentThreadRow
    var reactions: [Components.Schemas.Reaction]?
    var isHighlighted = false
    var canReply = true
    var showsRail = false
    var showsActions = true
    let onReply: () -> Void
    var onToggleReaction: (String) -> Void = { _ in }
    var onDoubleTap: () -> Void = {}
    var onJump: (CommentQuoteRow) -> Void = { _ in }
    var onDelete: (() -> Void)?
    var onReport: (() -> Void)?
    var onBlock: (() -> Void)?
    var onLongPress: ((CGRect) -> Void)?

    @ScaledMetric(relativeTo: .callout) private var nameLineHeight: CGFloat = 20

    private var canLongPress: Bool { !row.isDeleted && !row.isSystem }

    private var hasActions: Bool { showsActions && row.canReact }

    private var shownReactions: [Components.Schemas.Reaction] { reactions ?? row.reactions }

    private var time: String {
        if row.isSystem {
            return Self.systemTime.string(from: row.comment.createdAt)
        }
        return RelativeTimeFormatter.label(date: row.comment.createdAt, now: Date())
    }

    private static let systemTime: DateFormatter = {
        let formatter = DateFormatter()
        formatter.setLocalizedDateFormatFromTemplate("MMM d jm")
        return formatter
    }()

    private var showsBody: Bool { row.isDeleted || row.comment.body != nil }

    var body: some View {
        HStack(alignment: .top, spacing: MonacoTheme.Space.sm) {
            avatar
            VStack(alignment: .leading, spacing: 0) {
                byline
                if let quote = row.quote {
                    CommentQuote(quote: quote, rowID: row.id) { onJump(quote) }
                        .padding(.vertical, MonacoTheme.Space.xs)
                }
                if showsBody { bodyText }
                if let attachment = row.attachment {
                    AttachmentBubble(commentID: row.id, attachment: attachment)
                        .padding(.top, MonacoTheme.Space.s)
                }
                if hasActions { actionRow.padding(.top, MonacoTheme.Space.xs) }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .padding(.top, CommentThreadLayout.rowPadding)
        .padding(.bottom, hasActions ? CommentThreadLayout.actionRowBottom : CommentThreadLayout.rowPadding)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(alignment: .topLeading) { if showsRail { rail } }
        .background(isHighlighted ? MonacoTheme.surfaceSunken : Color.clear)
        .animation(.easeOut(duration: 0.2), value: isHighlighted)
        .frame(minHeight: CommentRowMetrics.replyTarget, alignment: .top)
        .contentShape(Rectangle())
        .onTapGesture(count: 2) { if row.canReact { onDoubleTap() } }
        .peekOnHold(isEnabled: canLongPress && onLongPress != nil) { onLongPress?($0) }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(row.spoken(age: time))
        .accessibilityIdentifier("comment-row-\(row.id)")
        .modifier(
            CommentActions(
                row: row, canReply: canReply, onReply: onReply, onReact: onDoubleTap, onJump: onJump,
                onReport: onReport, onBlock: onBlock, onDelete: onDelete))
    }

    private var rail: some View {
        Capsule()
            .fill(MonacoTheme.border)
            .frame(width: CommentThreadLayout.railWidth)
            .padding(.leading, MonacoTheme.Space.gutter + CommentThreadLayout.avatarSize / 2 - 1)
            .padding(.top, CommentThreadLayout.rowPadding + CommentThreadLayout.avatarSize + MonacoTheme.Space.xs)
            .padding(.bottom, MonacoTheme.Space.xs - CommentThreadLayout.rowPadding)
            .accessibilityHidden(true)
    }

    @ViewBuilder private var avatar: some View {
        if row.isSystem {
            Circle()
                .fill(MonacoTheme.surfaceSunken)
                .frame(width: CommentThreadLayout.avatarSize, height: CommentThreadLayout.avatarSize)
                .overlay {
                    Image(monaco: .bot).font(MonacoTheme.Typo.subhead).foregroundStyle(MonacoTheme.secondaryText)
                }
                .accessibilityHidden(true)
        } else {
            authorLink(
                identifier: "comment-avatar-\(row.id)", height: CommentThreadLayout.avatarSize,
                widthOverhang: CommentRowMetrics.replyTarget - CommentThreadLayout.avatarSize
            ) {
                MonacoAvatar(
                    photoURL: row.comment.author.photoUrl, displayName: row.authorName,
                    size: CommentThreadLayout.avatarSize, seed: row.authorID)
            }
            .accessibilityHidden(true)
        }
    }

    private var byline: some View {
        ViewThatFits(in: .horizontal) {
            HStack(alignment: .firstTextBaseline, spacing: MonacoTheme.Space.s) {
                nameLink
                timeLabel
            }
            VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
                nameLink
                timeLabel
            }
        }
    }

    private var nameLink: some View {
        authorLink(identifier: "comment-author-\(row.id)", height: nameLineHeight) {
            Text(row.authorName)
                .font(MonacoTheme.Typo.headline)
                .foregroundStyle(MonacoTheme.primaryText)
                .fixedSize(horizontal: false, vertical: true)
                .monacoPrivate()
        }
    }

    private var timeLabel: some View {
        Text(time)
            .font(MonacoTheme.Typo.subhead)
            .foregroundStyle(MonacoTheme.secondaryText)
            .fixedSize()
            .accessibilityHidden(true)
    }

    private var bodyText: some View {
        Text(row.text)
            .font(MonacoTheme.Typo.body)
            .lineSpacing(CommentThreadLayout.lineSpacing)
            .foregroundStyle(row.isDeleted ? MonacoTheme.secondaryText : MonacoTheme.bodyText)
            .fixedSize(horizontal: false, vertical: true)
            .accessibilityRespondsToUserInteraction(false)
            .accessibilityIdentifier("comment-body-\(row.id)")
            .monacoPrivate()
    }

    private var actionRow: some View {
        PostActionRow(
            target: .comment(row.id), reactions: shownReactions,
            replyIdentifier: canReply ? "comment-reply-\(row.id)" : nil, onToggle: onToggleReaction, onReply: onReply
        ) { EmptyView() }
    }

    @ViewBuilder private func authorLink(
        identifier: String, height: CGFloat, widthOverhang: CGFloat = 0, @ViewBuilder label: () -> some View
    ) -> some View {
        if row.opensAuthorProfile {
            NavigationLink(value: AnyAppRoute(UserProfileRoute(userID: row.authorID))) {
                label()
                    .padding(.horizontal, CommentRowMetrics.nameSlop(overhang: widthOverhang))
                    .frame(
                        minWidth: widthOverhang > 0 ? CommentRowMetrics.replyTarget : nil,
                        minHeight: CommentRowMetrics.replyTarget, alignment: .leading
                    )
                    .contentShape(Rectangle())
                    .padding(.horizontal, -CommentRowMetrics.nameSlop(overhang: widthOverhang))
            }
            .buttonStyle(.monacoPlain)
            .padding(.vertical, -CommentRowMetrics.replyOverhang(lineHeight: height))
            .padding(.trailing, -widthOverhang)
            .accessibilityIdentifier(identifier)
        } else {
            label()
        }
    }

}

private struct CommentActions: ViewModifier {
    let row: CommentThreadRow
    let canReply: Bool
    let onReply: () -> Void
    let onReact: () -> Void
    let onJump: (CommentQuoteRow) -> Void
    let onReport: (() -> Void)?
    let onBlock: (() -> Void)?
    let onDelete: (() -> Void)?

    func body(content: Content) -> some View {
        content
            .accessibilityAction(named: CommentsCopy.reply) { if canReply && row.canReact { onReply() } }
            .accessibilityAction(named: CommentsCopy.react) { if row.canReact { onReact() } }
            .accessibilityAction(named: CommentsCopy.goToQuote) {
                if let quote = row.quote, quote.canJump { onJump(quote) }
            }
            .accessibilityAction(named: "Copy") { if !row.isSystem { UIPasteboard.general.string = row.text } }
            .accessibilityAction(named: "Report") { onReport?() }
            .accessibilityAction(named: "Block") { onBlock?() }
            .accessibilityAction(named: CommentsCopy.delete) { onDelete?() }
    }
}
