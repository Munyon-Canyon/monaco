import MonacoAnalytics
import MonacoCore
import SwiftUI

enum HomePendingVotesSlot: HomeSection {
    static let isLive = true

    static func body(for context: Void) -> some View {
        HomePendingVotes()
    }
}

struct HomePendingVotes: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(PortfolioModel.self) private var portfolio: PortfolioModel?
    @Environment(ToastCenter.self) private var toasts
    @Environment(\.analytics) private var analytics
    @Environment(\.homeReads) private var reads
    @Environment(\.homeVoteNeeds) private var voteNeeds
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var model: HomePendingVotesModel?
    private static let shownVotes = 3
    private let makeModel: @MainActor (AppEnvironment) -> HomePendingVotesModel

    init(
        makeModel: @escaping @MainActor (AppEnvironment) -> HomePendingVotesModel = HomePendingVotes.liveModel
    ) {
        self.makeModel = makeModel
    }

    private var isHidden: Bool {
        guard portfolio != nil else { return false }
        let gate = HomeGate(portfolio: portfolio, reads: reads, balance: environment.balance.state)
        return !gate.shows { $0.showsProposals(openVotes: model?.waitingCount ?? 0) }
    }

    private var loadsVotes: Bool {
        guard let portfolio else { return true }
        return portfolio.summary.map { !$0.isFirstUse } ?? true
    }

    var body: some View {
        VStack(spacing: MonacoTheme.Space.sm) {
            if let model {
                if model.phase == .failed {
                    MonacoErrorRow(thing: "your votes", identifier: "home-proposals-error", inset: false) {
                        Task { await model.load() }
                    }
                }
                ForEach(model.waiting.prefix(Self.shownVotes)) { card in
                    HomeVoteRow(row: card.row) {
                        environment.navigator.open(ProposalRoute(proposalID: card.id), in: .home)
                    }
                }
                if model.waitingCount > Self.shownVotes {
                    Button("All \(model.waitingCount) votes") {
                        environment.navigator.open(PendingVotesRoute(), in: .home)
                    }
                    .buttonStyle(.monacoText)
                    .accessibilityIdentifier("home-proposals-see-all")
                }
            }
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .homeSlotHidden(isHidden)
        .animation(reduceMotion ? nil : .snappy, value: model?.cards.map(\.id))
        .task(id: loadsVotes) {
            guard loadsVotes else { return }
            let model = preparedModel()
            await model.load()
            await model.observe()
        }
        .onScreenVisibilityChange { model?.setVisible($0) }
        .onChange(of: voteSignature, initial: true) { _, _ in
            guard let model else { return }
            voteNeeds?.update(rows: model.rows, votedThisSession: model.votedIDs)
        }
    }

    private var voteSignature: [String] {
        model?.cards.map { "\($0.id)|\($0.isCommitted)" } ?? []
    }

    private func preparedModel() -> HomePendingVotesModel {
        if let model { return model }
        let created = makeModel(environment)
        HomeVoteCommit.install(on: created, environment: environment, toasts: toasts, analytics: analytics)
        model = created
        return created
    }

    static func liveModel(_ environment: AppEnvironment) -> HomePendingVotesModel {
        let model = HomePendingVotesModel(api: environment.api, hints: environment.hints)
        #if DEBUG
        if let scenario = ParitySampleScenario.matching(ProcessInfo.processInfo.arguments) {
            model.cardSetup = scenario.voteCardSetup
        }
        #endif
        return model
    }
}

struct HomeVoteRow: View {
    let row: HomePendingVote
    var showsVote = true
    var identifierPrefix = "home-vote"
    let open: () -> Void

    var body: some View {
        MonacoCard(style: .tight) {
            HStack(spacing: MonacoTheme.Space.sm) {
                Button(action: open) {
                    HStack(spacing: MonacoTheme.Space.sm) {
                        mark
                        VStack(alignment: .leading, spacing: 0) {
                            Text(HomeVoteCardModel.headline(of: row))
                                .font(MonacoTheme.Typo.headline)
                                .foregroundStyle(MonacoTheme.primaryText)
                            Text(row.whereAndWhen(now: .now))
                                .font(MonacoTheme.Typo.subhead)
                                .foregroundStyle(MonacoTheme.secondaryText)
                        }
                        .fixedSize(horizontal: false, vertical: true)
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.monacoPlain)
                .accessibilityIdentifier("\(identifierPrefix)-open-\(row.id)")
                if showsVote {
                    Button("Vote", action: open)
                        .buttonStyle(.monacoCompactProminent)
                        .accessibilityLabel("Vote on \(HomeVoteCardModel.headline(of: row))")
                        .accessibilityIdentifier("\(identifierPrefix)-\(row.id)")
                } else {
                    MonacoRowChevron()
                }
            }
        }
    }

    @ViewBuilder private var mark: some View {
        if row.isRule {
            SunkenGlyphMark(icon: .thesis, size: MonacoRowLayout.baseMarkSize)
        } else {
            StockMark(
                symbol: row.symbol ?? "", displayName: row.assetName ?? "", size: MonacoRowLayout.baseMarkSize,
                logoURL: row.logoURL)
        }
    }
}
