import MonacoCore
import SwiftUI

struct CastVote: Identifiable {
    let side: ProposalBallot
    let announce: () -> Void

    var id: String { side.id }
}

struct VotedSheet: View {
    let vote: CastVote
    let comments: CommentsModel

    @State private var text = ""
    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private static let dome: CGFloat = 44
    private static let fieldHeight: CGFloat = 50

    private var draft: CommentDraft { CommentDraft(text: text) }
    private var title: String { "You voted \(vote.side.rawValue)" }

    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
            HStack(spacing: MonacoTheme.Space.sm) {
                MonacoDome(size: Self.dome, isGo: vote.side == .yes) {
                    Image(monaco: vote.side == .yes ? .check : .close).font(MonacoTheme.Typo.headline)
                }
                .accessibilityHidden(true)
                Text(title)
                    .font(MonacoTheme.Typo.title)
                    .foregroundStyle(MonacoTheme.primaryText)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityAddTraits(.isHeader)
                    .accessibilityIdentifier("voted-sheet-title")
            }
            ComposerNotices(model: comments)
            TextField(
                "", text: $text,
                prompt: Text("Say why, if you like").foregroundStyle(MonacoTheme.secondaryText), axis: .vertical
            )
            .font(MonacoTheme.Typo.body)
            .foregroundStyle(MonacoTheme.primaryText)
            .tint(MonacoTheme.primaryText)
            .lineLimit(1...5)
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .padding(.vertical, MonacoTheme.Space.sm)
            .frame(minHeight: Self.fieldHeight)
            .monacoCarved(in: RoundedRectangle(cornerRadius: Self.fieldHeight / 2, style: .continuous))
            .accessibilityLabel("Say why, if you like")
            .accessibilityIdentifier("voted-sheet-field")
            .monacoPrivate()
            ComposerTooLong(draft: draft)
            buttons
        }
        .padding(.horizontal, MonacoTheme.Space.root)
        .padding(.top, MonacoTheme.Space.xl)
        .padding(.bottom, MonacoTheme.Space.s)
        .monacoFittedSheet(title: title, showsHeading: false)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("voted-sheet")
        .onDisappear(perform: vote.announce)
    }

    private var buttons: some View {
        let layout =
            dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(spacing: MonacoTheme.Space.s))
            : AnyLayout(HStackLayout(spacing: MonacoTheme.Space.s))
        return layout {
            Button("Skip") { dismiss() }
                .buttonStyle(.monacoSecondary)
                .accessibilityIdentifier("voted-sheet-skip")
            Button("Post") {
                Task { if await comments.post(draft) { dismiss() } }
            }
            .buttonStyle(.monacoPrimary)
            .disabled(draft.body == nil || comments.isPosting)
            .accessibilityIdentifier("voted-sheet-post")
        }
    }
}
