import MonacoAPI
import MonacoCore
import SwiftUI

struct PostActionRow<Share: View>: View {
    let target: ReactionTarget
    let reactions: [Components.Schemas.Reaction]
    var replyCount: Int?
    var replyIdentifier: String?
    let onToggle: (String) -> Void
    let onReply: () -> Void
    @ViewBuilder let share: Share

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var like: Components.Schemas.Reaction? { reactions.first { $0.emoji == QuickReactions.like } }
    private var others: [Components.Schemas.Reaction] { reactions.filter { $0.emoji != QuickReactions.like } }

    var body: some View {
        let layout =
            dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(ReactionFlowLayout(spacing: MonacoTheme.Space.xs))
            : AnyLayout(HStackLayout(spacing: MonacoTheme.Space.xs))
        VStack(alignment: .leading, spacing: 0) {
            layout {
                likeButton
                if let replyIdentifier {
                    Button(action: onReply) { PostActionLabel(icon: .reply, count: replyCount) }
                        .buttonStyle(.plain)
                        .accessibilityLabel(
                            replyCount.map { $0 == 0 ? "Reply" : $0 == 1 ? "1 reply" : "\($0) replies" } ?? "Reply"
                        )
                        .accessibilityIdentifier(replyIdentifier)
                }
                share
            }
            .padding(.leading, -PostActionLabel.inset)
            if !others.isEmpty {
                ReactionRow(
                    target: target, reactions: others, opensTrayOnLongPress: false, size: .compact, onToggle: onToggle
                ) { EmptyView() }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var likeButton: some View {
        let count = Int(like?.count ?? 0)
        let isMine = like?.mine == true
        return Button {
            Haptics.selection()
            onToggle(QuickReactions.like)
        } label: {
            PostActionLabel(icon: .heart, count: count, isOn: isMine)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(count == 0 ? "Like" : count == 1 ? "1 like" : "\(count) likes")
        .accessibilityAddTraits(isMine ? .isSelected : [])
        .accessibilityIdentifier("like-\(target.key)")
    }
}

struct PostActionLabel: View {
    static let inset: CGFloat = 10
    private static let minWidth: CGFloat = 62
    private static let height: CGFloat = 44

    let icon: MonacoIcon
    var count: Int?
    var isOn = false

    var body: some View {
        HStack(spacing: MonacoTheme.Space.titleGap) {
            Image(monaco: icon, filled: isOn).font(MonacoTheme.Typo.headline)
            if let count { Text("\(count)").font(MonacoTheme.Typo.dataCaption) }
        }
        .foregroundStyle(isOn ? MonacoTheme.loss : MonacoTheme.secondaryText)
        .lineLimit(1)
        .fixedSize()
        .padding(.horizontal, Self.inset)
        .frame(minWidth: Self.minWidth, minHeight: Self.height, alignment: .leading)
        .contentShape(Rectangle())
    }
}
