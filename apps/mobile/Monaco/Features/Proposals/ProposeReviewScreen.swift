import MonacoAPI
import MonacoCore
import SwiftUI

struct ProposeReviewScreen: View {
    let service: MonacoCore.ProposeService
    let cabalID: String
    let draft: MonacoCore.ProposalDraft
    let preview: MonacoCore.ProposePreview
    let trade: MonacoCore.ProposeTrade
    var buyName: String?
    var bestChain: MonacoCore.AssetBestChain?
    var logoURL: URL?
    let memory: MonacoCore.ProposeReviewMemory
    var sendsOnAppear = false

    @Environment(AppEnvironment.self) private var environment
    @Environment(\.hostMainTab) private var hostMainTab
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @FocusState private var isWriting: Bool
    @State private var model: MonacoCore.ProposeReviewModel?
    @State private var cabalFailed = false

    static let boxHeight: CGFloat = 200
    private static let boxInset: CGFloat = 18
    private static let boxLines = 5
    private static let lineGap: CGFloat = 4

    var body: some View {
        Group {
            if let model {
                content(model)
            } else if cabalFailed {
                EmptyState.loadFailed(identifier: "propose-review-error") { Task { await load() } }
                    .frame(maxHeight: .infinity, alignment: .top)
            } else {
                ProposeReviewSkeleton()
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
        .monacoCanvas()
        .monacoTabBarHidden()
        .navigationBarTitleDisplayMode(.inline)
        .navigationBarBackButtonHidden(model?.isSending == true || model?.proposalID != nil)
        .toolbar {
            ToolbarItem(placement: .principal) {
                Color.clear.frame(width: 1, height: MonacoTheme.Size.buttonSmall).accessibilityHidden(true)
            }
        }
        .task { await load() }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("propose-review-screen")
    }

    @ViewBuilder
    private func content(_ model: MonacoCore.ProposeReviewModel) -> some View {
        ZStack {
            if let proposalID = model.proposalID {
                sent(model, proposalID: proposalID)
                    .transition(reduceMotion ? .opacity : .opacity.combined(with: .scale(scale: 0.96)))
            } else {
                form(model)
            }
        }
        .animation(.smooth(duration: MonacoTheme.Motion.change), value: model.proposalID)
    }

    private func sent(_ model: MonacoCore.ProposeReviewModel, proposalID: String) -> some View {
        OutcomeView(tone: .done, title: ProposeFlowCopy.proposalSentTitle, message: model.sentMessage) {
            Button(ProposeFlowCopy.viewProposal) {
                let tab = hostMainTab ?? environment.navigator.selectedTab
                environment.navigator.closeProposeFlow(in: tab)
                environment.navigator.open(ProposalRoute(proposalID: proposalID), in: tab)
            }
            .buttonStyle(.monacoPrimary)
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .accessibilityIdentifier("propose-review-view-proposal")
        }
        .frame(maxHeight: .infinity)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                MonacoGlassButton(systemImage: "xmark", accessibilityLabel: "Close") {
                    environment.navigator.closeProposeFlow(in: hostMainTab ?? environment.navigator.selectedTab)
                }
                .accessibilityIdentifier("propose-review-close")
            }
            .withoutGlass()
        }
        .accessibilityIdentifier("propose-review-sent")
    }

    private func form(_ model: MonacoCore.ProposeReviewModel) -> some View {
        ScrollView {
            VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
                tradeRow(model)
                reasonBox(model)
                if model.isPreIpoBuy {
                    ProposalPreIpoLedger(
                        lines: model.preIpoLedger, eligibility: .eligible, showsEligibility: false,
                        identifier: "propose-review-preipo-ledger")
                }
            }
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .padding(.vertical, MonacoTheme.Space.s)
        }
        .scrollBounceBehavior(.basedOnSize)
        .scrollDismissesKeyboard(.interactively)
        .safeAreaInset(edge: .bottom) { footer(model) }
        .task {
            guard !sendsOnAppear, !dynamicTypeSize.isAccessibilitySize else { return }
            isWriting = true
        }
    }

    private func tradeRow(_ model: MonacoCore.ProposeReviewModel) -> some View {
        let layout =
            dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: MonacoTheme.Space.s))
            : AnyLayout(HStackLayout(spacing: MonacoTheme.Space.sm))
        return layout {
            StockMark(
                symbol: model.symbol, displayName: model.assetDisplayName, assetKind: model.assetKind,
                size: ProposeAmountScreen.markSize, logoURL: logoURL)
            VStack(alignment: .leading, spacing: 0) {
                Text(model.tradeTitle)
                    .font(MonacoTheme.Typo.title)
                    .foregroundStyle(MonacoTheme.primaryText)
                Text(model.tradeLine)
                    .font(MonacoTheme.Typo.subhead)
                    .foregroundStyle(MonacoTheme.secondaryText)
                    .fixedSize(horizontal: false, vertical: true)
                    .monacoPrivate()
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            if let amount = model.tradeAmount {
                Text(amount)
                    .font(MonacoTheme.Typo.title)
                    .foregroundStyle(MonacoTheme.primaryText)
                    .monacoPrivateFigure()
            }
        }
        .minimumScaleFactor(0.7)
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("propose-review-header")
    }

    private func reasonBox(_ model: MonacoCore.ProposeReviewModel) -> some View {
        VStack(alignment: .trailing, spacing: MonacoTheme.Space.s) {
            ZStack(alignment: .topLeading) {
                if model.thesis.isEmpty {
                    Text(model.thesisPrompt)
                        .foregroundStyle(MonacoTheme.secondaryText)
                        .fixedSize(horizontal: false, vertical: true)
                        .accessibilityHidden(true)
                }
                TextField("", text: Binding(get: { model.thesis }, set: { model.setThesis($0) }), axis: .vertical)
                    .lineLimit(1...Self.boxLines)
                    .focused($isWriting)
                    .accessibilityLabel(model.thesisPrompt)
                    .accessibilityHint(Self.thesisHint)
                    .accessibilityIdentifier("propose-review-thesis-field")
            }
            .font(MonacoTheme.Typo.writing)
            .lineSpacing(Self.lineGap)
            .foregroundStyle(MonacoTheme.primaryText)
            .tint(MonacoTheme.primaryText)
            .disabled(model.isSending)
            .padding(.horizontal, Self.boxInset)
            .padding(.vertical, MonacoTheme.Space.m)
            .frame(maxWidth: .infinity, minHeight: Self.boxHeight, alignment: .topLeading)
            .monacoCarved(in: RoundedRectangle(cornerRadius: MonacoTheme.Radius.card, style: .continuous))
            .contentShape(Rectangle())
            .onTapGesture { isWriting = true }
            .monacoPrivate()
            if let counter = model.thesisCounter {
                Text(counter)
                    .font(MonacoTheme.Typo.caption.monospacedDigit())
                    .foregroundStyle(MonacoTheme.secondaryText)
                    .accessibilityLabel(Self.counterSpeech(counter))
                    .accessibilityIdentifier("propose-review-thesis-counter")
            }
        }
    }

    private func footer(_ model: MonacoCore.ProposeReviewModel) -> some View {
        VStack(spacing: MonacoTheme.Space.sm) {
            if let message = model.errorMessage {
                MonacoNotice(
                    .error, title: message == model.errorNotice ? nil : model.errorNotice, message: message
                )
                .accessibilityIdentifier("propose-review-error-notice")
            }
            if let problem = model.chainProblem {
                Text(problem).font(MonacoTheme.Typo.subhead).foregroundStyle(MonacoTheme.secondaryText)
                    .accessibilityIdentifier("propose-review-chain-problem")
            }
            MonacoSlideToSend(title: model.sendTitle) {
                isWriting = false
                await model.send()
            }
            .disabled(!model.canSend)
            .accessibilityIdentifier("propose-review-send")
        }
        .animation(
            reduceMotion ? .easeOut(duration: MonacoTheme.Motion.press) : .snappy(duration: MonacoTheme.Motion.change),
            value: model.errorMessage
        )
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .padding(.vertical, MonacoTheme.Space.sm)
        .background(MonacoTheme.canvas)
    }

    static var thesisHint: String { "Optional. Up to \(MonacoCore.ProposeReasonRules.thesisLimit) characters." }

    static func counterSpeech(_ counter: String) -> String {
        counter.replacingOccurrences(of: " / ", with: " of ") + " characters"
    }

    private func preIpoProfile() async -> PreIpoDetail.Profile? {
        let symbol = trade.symbol
        let detail = try? await environment.api.read { client in
            try await client.getAsset(path: .init(symbol: symbol)).ok.body.json
        }
        return detail.flatMap { PreIpoDetail($0)?.profile }
    }

    private func load() async {
        guard model == nil else { return }
        if let held = memory.model(for: draft) {
            model = held
            return
        }
        cabalFailed = false
        do {
            let cabal = try await MonacoCore.ProposeCabalInfo.load(api: environment.api, cabalID: cabalID)
            let built = memory.hold(
                MonacoCore.ProposeReviewModel(
                    service: service, cabalID: cabalID, cabal: cabal, draft: draft, preview: preview, trade: trade,
                    buyName: buyName, bestChain: bestChain))
            if built.isPreIpoBuy { built.setPreIpo(await preIpoProfile()) }
            model = built
        } catch {
            cabalFailed = true
            return
        }
        if sendsOnAppear { await model?.send() }
    }
}

private struct ProposeReviewSkeleton: View {
    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
            HStack(spacing: MonacoTheme.Space.sm) {
                SkeletonBlock(
                    width: ProposeAmountScreen.markSize, height: ProposeAmountScreen.markSize,
                    radius: MonacoTheme.Radius.field)
                VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
                    SkeletonBar(width: nil)
                    SkeletonBar(width: nil)
                }
            }
            SkeletonBlock(width: nil, height: ProposeReviewScreen.boxHeight, radius: MonacoTheme.Radius.card)
            Spacer(minLength: 0)
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .padding(.top, MonacoTheme.Space.s)
        .accessibilityHidden(true)
    }
}
