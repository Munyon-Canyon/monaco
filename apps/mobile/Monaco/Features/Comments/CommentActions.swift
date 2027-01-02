import MonacoAPI
import MonacoCore
import SwiftUI

struct CommentActionsTarget: Identifiable {
    let row: CommentThreadRow
    let frame: CGRect

    var id: String { row.id }
}

struct CommentActionsOverlay: View {
    let row: CommentThreadRow
    let frame: CGRect
    var reactions: [Components.Schemas.Reaction]?
    var canReply = true
    let onReact: (String) -> Void
    let onOpenPicker: () -> Void
    let onReply: () -> Void
    let onCopy: () -> Void
    var onReport: (() -> Void)?
    var onBlock: (() -> Void)?
    var onDelete: (() -> Void)?
    let onDismiss: () -> Void

    var body: some View {
        PeekOverlay(
            target: .comment(row.id), frame: frame, identifier: "comment-actions-\(row.id)", actions: actions,
            onReact: onReact, onOpenPicker: onOpenPicker, onDismiss: onDismiss
        ) {
            CommentRow(row: row, showsActions: false, onReply: {})
        }
    }

    private var actions: [PeekAction] {
        var actions: [PeekAction] = []
        if row.canReact {
            let isLiked = (reactions ?? row.reactions).contains { $0.emoji == QuickReactions.like && $0.mine }
            actions.append(
                PeekAction(id: "comment-action-like", title: isLiked ? "Unlike" : "Like", icon: .heart, isOn: isLiked) {
                    onReact(QuickReactions.like)
                })
            if canReply {
                actions.append(
                    PeekAction(id: "comment-action-reply", title: CommentsCopy.reply, icon: .reply, perform: onReply))
            }
        }
        actions.append(PeekAction(id: "comment-action-copy", title: "Copy", icon: .copy, perform: onCopy))
        if let onReport {
            actions.append(
                PeekAction(
                    id: "comment-action-report", title: "Report", icon: .report, isDestructive: true, perform: onReport)
            )
        }
        if let onBlock {
            actions.append(
                PeekAction(
                    id: "comment-action-block", title: "Block \(row.authorName)", icon: .block, isDestructive: true,
                    perform: onBlock))
        }
        if let onDelete {
            actions.append(
                PeekAction(
                    id: "comment-action-delete", title: CommentsCopy.delete, icon: .trash, isDestructive: true,
                    perform: onDelete))
        }
        return actions
    }
}
