import MonacoAPI
import MonacoCore
import SwiftUI
import UIKit

enum CommentThreadHeaderMetrics {
    static let top = MonacoTheme.Space.sm
    static let bottom = MonacoTheme.Space.s
}

struct CommentThreadView: View {
    let model: CommentsModel
    var pinsHeader = false
    var showsHeader = true
    var previewRoots: Int?
    var showsAll: Binding<Bool> = .constant(true)
    @Environment(\.sectionScrollProxy) private var scroll
    @State private var deleting: CommentThreadRow?
    @State private var reporting: ReportTarget?
    @State private var blocking: BlockTarget?
    @State private var actions: CommentActionsTarget?
    @State private var picking: CommentThreadRow?
    @State private var afterDismiss: (() -> Void)?
    @Environment(ToastCenter.self) private var toasts

    var body: some View {
        thread
            .task(id: model.scrollRequest) { await scrollToRequest() }
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("comment-thread")
            .commentNotices(model)
            .reportSheet($reporting)
            .blockConfirmation($blocking)
            .fullScreenCover(item: $actions, onDismiss: runAfterDismiss) { target in
                actionsOverlay(target)
                    .presentationBackground(.clear)
            }
            .sheet(item: $picking) { row in
                EmojiPickerSheet(onPick: { emoji in Task { await model.react(emoji, to: row) } })
            }
            .onReceive(NotificationCenter.default.publisher(for: .monacoBlocksChanged)) { _ in
                Task { await model.refresh() }
            }
            .confirmationDialog(
                "Delete this comment?",
                isPresented: Binding(get: { deleting != nil }, set: { if !$0 { deleting = nil } }),
                titleVisibility: .visible,
                presenting: deleting
            ) { row in
                Button(CommentsCopy.delete, role: .destructive) { Task { await model.delete(row) } }
                Button("Cancel", role: .cancel) {}
            }
    }

    @ViewBuilder private var thread: some View {
        if pinsHeader {
            LazyVStack(alignment: .leading, spacing: 0, pinnedViews: [.sectionHeaders]) {
                Section {
                    content
                } header: {
                    pinnedHeader
                }
            }
        } else {
            VStack(alignment: .leading, spacing: 0) {
                if showsHeader {
                    MonacoSectionHeader(CommentsCopy.title, count: model.commentCount)
                        .secondaryCount()
                        .padding(.horizontal, MonacoTheme.Space.gutter)
                }
                content
            }
        }
    }

    private var pinnedHeader: some View {
        HStack(spacing: MonacoTheme.Space.s) {
            Text(CommentsCopy.title)
                .font(MonacoTheme.Typo.section)
                .foregroundStyle(MonacoTheme.primaryText)
                .accessibilityAddTraits(.isHeader)
            if model.commentCount > 0 {
                Text("\(model.commentCount)")
                    .font(MonacoTheme.Typo.section.monospacedDigit())
                    .foregroundStyle(MonacoTheme.secondaryText)
            }
        }
        .padding(.top, CommentThreadHeaderMetrics.top)
        .padding(.bottom, CommentThreadHeaderMetrics.bottom)
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(MonacoTheme.canvas)
        .accessibilityIdentifier("comment-thread-header")
    }

    @ViewBuilder private var content: some View {
        switch model.phase {
        case .loading:
            CommentSkeleton()
                .accessibilityElement(children: .ignore)
                .accessibilityLabel("Loading comments")
                .accessibilityIdentifier("comment-thread-loading")
        case .empty:
            EmptyState(
                title: CommentsCopy.empty, message: CommentsCopy.emptyMessage, systemImage: MonacoIcon.chat.symbol
            )
            .accessibilityIdentifier("comment-thread-empty")
        case .failed:
            MonacoErrorRow(thing: "comments", identifier: "comment-thread-error") {
                Task { await model.load() }
            }
        case .loaded:
            loaded
        }
    }

    private var loaded: some View {
        LazyVStack(alignment: .leading, spacing: 0) {
            let entries = shownEntries
            ForEach(Array(entries.enumerated()), id: \.element.id) { index, entry in
                let isRailed = index + 1 < entries.count && entries[index + 1].continuesThread
                switch entry {
                case .row(let row):
                    commentRow(row, showsRail: isRailed)
                    if !isRailed, index + 1 < entries.count {
                        MonacoRule().padding(.horizontal, MonacoTheme.Space.gutter)
                    }
                case .fold(let rootID, let count, let isExpanded):
                    CommentFoldButton(rootID: rootID, count: count, isExpanded: isExpanded) {
                        if isExpanded { model.collapse(rootID: rootID) } else { model.expand(rootID: rootID) }
                    }
                    .id(entry.id)
                }
            }
            if let roots = previewRoots, !showsAll.wrappedValue {
                if model.showsAllRepliesLink(roots: roots) {
                    CommentAllRepliesLink(count: model.commentCount, identifier: "proposal-all-replies") {
                        showsAll.wrappedValue = true
                    }
                }
            } else if model.isLoadingMore {
                CommentSkeleton(rows: 1)
            } else if model.hasMore {
                CommentAllRepliesLink(count: model.commentCount) { Task { await model.loadMore() } }
            }
            if model.hasMore, previewRoots == nil || showsAll.wrappedValue {
                Color.clear.frame(height: 1)
                    .onAppear { Task { await model.loadMore() } }
            }
        }
        .frame(maxWidth: .infinity)
    }
}

extension CommentThreadView {
    fileprivate var shownEntries: [CommentThreadEntry] {
        guard let roots = previewRoots, !showsAll.wrappedValue else { return model.entries }
        return model.previewEntries(roots: roots)
    }

    fileprivate func commentRow(_ row: CommentThreadRow, showsRail: Bool) -> some View {
        CommentRow(
            row: row,
            reactions: model.reactions(for: row),
            isHighlighted: model.highlightedID == row.id,
            canReply: !model.canCommentKnown || model.canComment,
            showsRail: showsRail,
            onReply: { model.presentReplySheet(.comment(row)) },
            onToggleReaction: { emoji in Task { await model.react(emoji, to: row) } },
            onDoubleTap: { Task { await model.doubleTap(row) } },
            onJump: { model.jump(to: $0) },
            onDelete: deleteAction(row),
            onReport: reportAction(row),
            onBlock: blockAction(row),
            onLongPress: { frame in present(CommentActionsTarget(row: row, frame: frame)) }
        )
        .id(row.id)
    }

    fileprivate func reportAction(_ row: CommentThreadRow) -> (() -> Void)? {
        guard !row.comment.isMine && !row.isDeleted && !row.isSystem else { return nil }
        return { reporting = ReportTarget(kind: .comment, targetID: row.id) }
    }

    fileprivate func blockAction(_ row: CommentThreadRow) -> (() -> Void)? {
        guard !row.comment.isMine && !row.isDeleted && !row.isSystem else { return nil }
        let author = row.comment.author
        return { blocking = BlockTarget(userID: row.authorID, name: author.displayName, handle: author.handle ?? "") }
    }

    fileprivate func deleteAction(_ row: CommentThreadRow) -> (() -> Void)? {
        guard row.comment.isMine && !row.isDeleted else { return nil }
        return { deleting = row }
    }

    fileprivate func present(_ target: CommentActionsTarget) {
        var transaction = Transaction()
        transaction.disablesAnimations = true
        withTransaction(transaction) { actions = target }
    }

    fileprivate func dismissActions() {
        var transaction = Transaction()
        transaction.disablesAnimations = true
        withTransaction(transaction) { actions = nil }
    }

    fileprivate func runAfterDismiss() {
        let work = afterDismiss
        afterDismiss = nil
        work?()
    }

    fileprivate func actionsOverlay(_ target: CommentActionsTarget) -> some View {
        let row = target.row
        return CommentActionsOverlay(
            row: row, frame: target.frame, reactions: model.reactions(for: row),
            canReply: !model.canCommentKnown || model.canComment,
            onReact: { emoji in afterDismiss = { Task { await model.react(emoji, to: row) } } },
            onOpenPicker: { afterDismiss = { picking = row } },
            onReply: { afterDismiss = { model.presentReplySheet(.comment(row)) } },
            onCopy: {
                UIPasteboard.general.string = row.text
                afterDismiss = { toasts.show(success: "Copied") }
            },
            onReport: reportAction(row).map { work in { afterDismiss = work } },
            onBlock: blockAction(row).map { work in { afterDismiss = work } },
            onDelete: deleteAction(row).map { work in { afterDismiss = work } },
            onDismiss: { dismissActions() }
        )
    }

    fileprivate func scrollToRequest() async {
        guard let request = model.scrollRequest else { return }
        await Task.yield()
        withAnimation { scroll?.scrollTo(request.id, anchor: .center) }
    }
}

private struct CommentFoldButton: View {
    let rootID: String
    let count: Int
    let isExpanded: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: MonacoTheme.Space.s) {
                Text(isExpanded ? CommentsCopy.hideReplies : CommentsCopy.viewReplies(count))
                    .font(MonacoTheme.Typo.subhead)
                Image(monaco: .chevronDown)
                    .font(MonacoTheme.Typo.caption)
                    .rotationEffect(.degrees(isExpanded ? 180 : 0))
            }
            .foregroundStyle(MonacoTheme.secondaryText)
            .frame(minHeight: CommentRowMetrics.replyTarget, alignment: .leading)
            .frame(maxWidth: .infinity, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .padding(.leading, CommentThreadLayout.textLeading)
        .padding(.trailing, MonacoTheme.Space.gutter)
        .accessibilityLabel(isExpanded ? CommentsCopy.hideReplies : CommentsCopy.viewReplies(count))
        .accessibilityIdentifier("comment-fold-\(rootID)")
    }
}

private struct CommentSkeleton: View {
    var rows = 3

    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.l) {
            ForEach(0..<rows, id: \.self) { _ in
                HStack(alignment: .top, spacing: MonacoTheme.Space.sm) {
                    SkeletonBlock(
                        width: CommentThreadLayout.avatarSize, height: CommentThreadLayout.avatarSize,
                        radius: CommentThreadLayout.avatarSize / 2)
                    VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
                        SkeletonFraction(SkeletonMetrics.rowSubtitleFraction) { SkeletonBar() }
                        SkeletonFraction(SkeletonMetrics.rowTitleFraction) { SkeletonBar() }
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .padding(.vertical, CommentThreadLayout.rowPadding)
    }
}

extension View {
    func commentNotices(_ model: CommentsModel) -> some View {
        modifier(CommentNotices(model: model))
    }
}

private struct CommentNotices: ViewModifier {
    let model: CommentsModel
    @Environment(ToastCenter.self) private var toasts

    func body(content: Content) -> some View {
        content
            .onChange(of: model.noticeTick) { _, _ in
                switch model.notice {
                case .failure(let error): toasts.show(error)
                case .deleted: toasts.show(success: CommentsCopy.deleted)
                case nil: break
                }
            }
            .onChange(of: model.reactionNoticeTick) { _, _ in
                if let message = model.reactionNotice { toasts.current = MonacoToast(message: message) }
            }
    }
}

private struct CommentAllRepliesLink: View {
    let count: Int
    var identifier = "comment-all-replies"
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: MonacoTheme.Space.s) {
                Text("All \(count) replies")
                    .font(MonacoTheme.Typo.subhead)
                Image(monaco: .chevron)
                    .font(MonacoTheme.Typo.caption)
            }
            .foregroundStyle(MonacoTheme.secondaryText)
            .frame(minHeight: CommentRowMetrics.replyTarget, alignment: .leading)
            .frame(maxWidth: .infinity, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .accessibilityIdentifier(identifier)
    }
}
