import MonacoCore
import SwiftUI

struct ProposalScreen: View {
    static let sections: [any ProposalSection.Type] = [
        ProposalDetailSlot.self,
        ProposalCommentsSlot.self,
    ]

    let context: ProposalContext
    let sections: [any ProposalSection.Type]
    @Environment(AppEnvironment.self) private var environment
    @State private var comments: CommentsModel?
    @State private var detail = ProposalDetailBox()
    @State private var refresh = ScreenRefresh()
    @State private var castVote: CastVote?
    @Environment(\.presentsVotedSheet) private var presentsVotedSheet

    init(proposalID: String, sections: [any ProposalSection.Type] = Self.sections) {
        self.context = ProposalContext(proposalID: proposalID)
        self.sections = sections
    }

    var body: some View {
        let sections = sections.map { $0.erased }
        if SectionStack<ProposalContext>.live(sections).isEmpty {
            NotMigratedView(screen: "Proposal")
        } else {
            let model = detail.model(proposalID: context.proposalID, environment: environment)
            SectionStack(context: context, sections: sections, spacing: 0)
                .environment(\.proposalComments, comments)
                .environment(\.proposalDetail, model)
                .environment(\.canvasHasOrbs, false)
                .environment(\.votedSheetIsUp, castVote != nil)
                .environment(refresh)
                .refreshable { await refresh.run() }
                .monacoTabBarHidden()
                .toolbar {
                    ToolbarItem(placement: .principal) { Color.clear.accessibilityHidden(true) }
                    if let comments, comments.canComment, isOpen(model) {
                        ToolbarItem(placement: .topBarTrailing) {
                            MonacoGlassButton(
                                systemImage: MonacoIcon.chat.filled, accessibilityLabel: CommentsCopy.reply,
                                placement: .toolbar
                            ) {
                                comments.presentReplySheet(.thread)
                            }
                            .accessibilityIdentifier("proposal-reply")
                        }
                    }
                }
                .dockedComposer { dock(model) }
                .sheet(item: $castVote) { vote in
                    if let comments { VotedSheet(vote: vote, comments: comments) }
                }
                .onChange(of: comments?.canCommentKnown) { _, isKnown in
                    if isKnown == true, let presentsVotedSheet { castVote = CastVote(side: presentsVotedSheet) {} }
                }
                .task {
                    let model = preparedComments()
                    await model.load()
                    await model.observe()
                }
                .onScreenVisibilityChange { comments?.setVisible($0) }
        }
    }

    private func isOpen(_ model: ProposalDetailModel) -> Bool {
        model.summary?.state(now: .now).isOpen == true
    }

    private func dock(_ model: ProposalDetailModel) -> some View {
        VStack(spacing: 0) {
            if let summary = model.summary, isOpen(model) {
                ProposalVoteSection(model: model, summary: summary, comments: comments, castVote: $castVote)
            }
            if let comments {
                CommentComposerBar(
                    model: comments, thesis: model.summary?.thesis, offersPoll: true, asksCabal: true,
                    showsBar: model.summary != nil && (!isOpen(model) || comments.canCommentFailed))
            }
        }
        .padding(.top, model.summary == nil ? 0 : MonacoTheme.Space.xl)
        .background { if model.summary != nil { MonacoDockFade(height: MonacoTheme.Space.xl) } }
    }

    private func preparedComments() -> CommentsModel {
        if let comments { return comments }
        let created = CommentsModel(
            source: ProposalCommentsSource(proposalID: context.proposalID, api: environment.api),
            hints: environment.hints, clock: ContinuousClock(),
            reactions: ReactionsModel(api: environment.api, clock: ContinuousClock()))
        comments = created
        return created
    }
}
