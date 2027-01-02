import MonacoAPI
import MonacoCore
import SwiftUI

enum ProposalDetailSlot: ProposalSection {
    static let isLive = true

    static func body(for context: ProposalContext) -> some View {
        ProposalDetailSlotView()
    }
}

private struct PassedMomentTrigger: Identifiable {
    let id: String
}

private enum ProposalInfoSheet: String, Identifiable {
    case price, estimate
    var id: String { rawValue }
}

struct ProposalDetailSlotView: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @Environment(ScreenRefresh.self) private var refresh: ScreenRefresh?
    @Environment(\.proposalDetail) private var model
    @Environment(\.votedSheetIsUp) private var votedSheetIsUp
    @Environment(\.presentsProposalVotes) private var presentsVotes
    @State private var pause: ProposalPauseModel?
    @State private var showsVotes = false
    @State private var confirmingWithdrawal = false
    @State private var infoSheet: ProposalInfoSheet?
    @State private var passedMoment: PassedMomentTrigger?

    var body: some View {
        content
            .navigationTitle("Proposal")
            .navigationBarTitleDisplayMode(.inline)
            .task { await run() }
            .onScreenVisibilityChange {
                model?.setVisible($0)
                pause?.setVisible($0)
            }
            .onAppear { if presentsVotes { showsVotes = true } }
            .onChange(of: model?.value, initial: true) { presentPassedMomentIfDue() }
            .onChange(of: otherSheetIsUp) { presentPassedMomentIfDue() }
            .sheet(isPresented: $showsVotes) {
                ProposalVotesSheet(model: model)
            }
            .sheet(item: $infoSheet) { sheet in
                switch sheet {
                case .price: if let asset = model?.asset { MarketStatsSheet(facts: asset.marketStats) }
                case .estimate: if let preIpo = model?.asset?.preIpo { EstimateInfoSheet(preIpo: preIpo) }
                }
            }
            .fullScreenCover(item: $passedMoment) { _ in
                passedSheet
            }
            .confirmationDialog(
                "Withdraw this proposal?", isPresented: $confirmingWithdrawal, titleVisibility: .visible
            ) {
                Button("Withdraw", role: .destructive) { withdraw() }
                    .accessibilityIdentifier("proposal-withdraw-confirm")
                Button("Cancel", role: .cancel) {}
                    .accessibilityIdentifier("proposal-withdraw-cancel")
            } message: {
                Text("Votes so far are dropped.")
            }
    }

    private var otherSheetIsUp: Bool {
        showsVotes || votedSheetIsUp || infoSheet != nil || confirmingWithdrawal
            || environment.pushPrePrompt.isPresented
            || environment.navigator.voteHold != nil || environment.navigator.deposit != nil
    }

    private func presentPassedMomentIfDue() {
        guard passedMoment == nil, !otherSheetIsUp, let detail = model?.value,
            let viewerID = environment.viewer?.userID
        else { return }
        let store = environment.passedMoments.store(for: viewerID)
        guard store.shouldShow(detail: detail), let filledAt = detail.summary.swap?.filledAt,
            let model, ProposalPassedMoment(detail: detail, model: model, viewerID: viewerID) != nil
        else { return }
        store.markSeen(id: detail.id, filledAt: filledAt)
        passedMoment = PassedMomentTrigger(id: detail.id)
    }

    @ViewBuilder private var passedSheet: some View {
        if let model, let detail = model.value,
            let moment = ProposalPassedMoment(detail: detail, model: model, viewerID: environment.viewer?.userID)
        {
            ProposalPassedSheet(moment: moment) {
                environment.navigator.open(
                    CabalRoute(id: detail.summary.cabalID), in: environment.navigator.selectedTab)
            }
        }
    }

    @ViewBuilder private var content: some View {
        if let detail = model?.value, let summary = model?.summary, let model {
            loaded(detail, summary, model)
        } else if model?.errorMessage != nil {
            EmptyState(
                title: "Couldn't load this view",
                message: "Your existing information hasn't been changed. Try again when your connection is available.",
                actionTitle: "Try again", systemImage: MonacoIcon.offline.symbol
            ) {
                Task { await model?.load() }
            }
            .accessibilityIdentifier("proposal-detail-error")
        } else {
            skeleton
        }
    }

    private func loaded(_ detail: ProposalDetail, _ summary: ProposalSummary, _ model: ProposalDetailModel)
        -> some View
    {
        let state = summary.state(now: .now)
        let facts = ProposalFacts.make(detail: detail, asset: model.asset)
        return VStack(alignment: .leading, spacing: MonacoTheme.Space.section) {
            ProposalHero(
                model: model, summary: summary, facts: facts, paused: pause?.isPaused == true,
                onInfo: { infoSheet = facts?.info == .estimate ? .estimate : .price }
            )
            .contextMenu {
                if state.isOpen {
                    ShareLink("Share", item: SharePayload.fallbackURL).accessibilityIdentifier("proposal-share")
                }
            }
            if let preIpo = model.asset?.preIpo, let profile = preIpo.profile {
                ProposalPreIpoLedger(
                    lines: profile.ledger, eligibility: preIpo.eligibility, fillLine: profile.fillLine)
            }
            if !state.isOpen { closed(detail, summary, model) }
            if model.canWithdraw { withdrawButton }
            MonacoRule()
        }
    }

    @ViewBuilder private func closed(_ detail: ProposalDetail, _ summary: ProposalSummary, _ model: ProposalDetailModel)
        -> some View
    {
        let isSell = summary.kind == "sell"
        let units = detail.stats.sharesAtomics.flatMap {
            ProposalResultCopy.pendingUnits(
                atomics: $0, decimals: detail.stats.tokenDecimals,
                exact: detail.stats.sharesExact || isSell,
                kind: model.asset?.kind ?? .stock)
        }
        ProposalResultCard(
            status: summary.status, tally: summary.tally,
            caption: ProposalResultCopy.caption(
                status: summary.status, tally: summary.tally, swap: summary.swap, isSell: isSell,
                pendingUnits: units, statusMessage: summary.statusMessage, isRule: summary.isRule),
            accessibilitySummary: ProposalStepper.make(
                status: summary.status, isSell: isSell, swapFailed: summary.swap?.status == "failed",
                expiresAt: summary.expiresAt, failureMessage: summary.swap?.failureMessage,
                statusMessage: summary.statusMessage, priceMoved: summary.swap?.isPriceMoved == true,
                isRule: summary.isRule
            ).accessibilityLabel,
            sides: model.sides(viewerID: environment.viewer?.userID)
        ) {
            resultAction(summary, model)
        }
        if summary.status != .failed { ProposalReceiptCard(model: model, detail: detail) }
    }

    @ViewBuilder private func resultAction(_ summary: ProposalSummary, _ model: ProposalDetailModel) -> some View {
        let isMember = model.members.contains { $0.id == environment.viewer?.userID }
        switch ProposalResultCopy.action(status: summary.status, canPropose: isMember, isRule: summary.isRule) {
        case .share where summary.swap?.filledAt != nil:
            NavigationLink(value: AnyAppRoute(ShareRoute(.passedProposal(id: summary.id)))) {
                Label("Share", systemImage: MonacoIcon.share.symbol)
            }
            .buttonStyle(.monacoCompact)
            .accessibilityIdentifier("proposal-share-result")
        case .share:
            ShareLink(item: SharePayload.fallbackURL) {
                Label("Share", systemImage: MonacoIcon.share.symbol)
            }
            .buttonStyle(.monacoCompact)
            .accessibilityIdentifier("proposal-share-result")
        case .proposeAgain:
            NavigationLink(
                value: AnyAppRoute(
                    ProposeFromAssetRoute(
                        symbol: summary.symbol, kind: summary.kind == "sell" ? .sell : .buy,
                        prefill: ProposePrefill(cabalID: summary.cabalID)))
            ) {
                Label("Propose again", systemImage: MonacoIcon.refresh.symbol)
            }
            .buttonStyle(.monacoCompact)
            .accessibilityIdentifier("proposal-propose-again")
        case nil:
            EmptyView()
        }
    }

    private var withdrawButton: some View {
        Button {
            confirmingWithdrawal = true
        } label: {
            Text("Withdraw proposal").foregroundStyle(MonacoTheme.loss)
        }
        .buttonStyle(.monacoCompact)
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .accessibilityIdentifier("proposal-withdraw")
    }

    private static let skeletonFace: CGFloat = 48
    private static let skeletonBox: CGFloat = 138

    private var skeleton: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
            HStack(spacing: MonacoTheme.Space.sm) {
                SkeletonBlock(width: Self.skeletonFace, height: Self.skeletonFace, radius: Self.skeletonFace / 2)
                VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
                    SkeletonBar(width: 72)
                    SkeletonBar(width: 120)
                }
            }
            SkeletonTitle()
            SkeletonFraction(0.7) { SkeletonTitle() }
            SkeletonBlock(height: Self.skeletonBox, radius: MonacoTheme.Radius.box)
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Loading proposal")
    }

    private func run() async {
        guard let model else { return }
        refresh?.register("proposal-detail") {
            await model.refresh()
            await model.loadPriceCurve()
        }
        if model.value == nil { await model.load() }
        guard let cabalID = model.value?.summary.cabalID else { return }
        async let detailHints: Void = model.observe()
        let pause =
            self.pause
            ?? ProposalPauseModel(
                cabalID: cabalID, repository: ProposalsRepository(api: environment.api), hints: environment.hints)
        self.pause = pause
        await pause.load()
        await pause.observe()
        await detailHints
    }

    private func withdraw() {
        Task {
            guard let model else { return }
            await model.withdraw()
            if model.didWithdraw {
                toasts.show(success: "Proposal withdrawn.")
            } else if let message = model.errorMessage {
                toasts.current = MonacoToast(message: message)
            }
        }
    }
}
