import MonacoAPI
import MonacoCore
import SwiftUI

struct AssetDetailClientView: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @Environment(\.hostMainTab) private var hostMainTab
    let symbol: String
    let seed: AssetSeed?
    @State private var model: AssetDetailClientModel?
    @State private var scrubbedIndex: Int?
    @State private var priceTick: MonacoPriceTick?
    @State private var showsStatsInfo = false
    @State private var discussion: AssetDiscussionModel?
    @State private var pane = AssetDetailPane.initial
    @State private var isTitleFolded = false

    private static let foldOffset: CGFloat = 56

    init(symbol: String, seed: AssetSeed? = nil, model: AssetDetailClientModel? = nil) {
        self.symbol = symbol
        self.seed = seed
        _model = State(initialValue: model)
    }

    private var tab: MainTab { hostMainTab ?? .stocks }

    var body: some View {
        content
            .navigationBarTitleDisplayMode(.inline)
            .monacoTabBarHidden()
            .toolbar { toolbar }
            .sheet(isPresented: $showsStatsInfo) {
                if let facts = model?.detail?.marketStats { AssetMarketStatsInfo(facts: facts) }
            }
            .task {
                let discussion =
                    discussion
                    ?? AssetDiscussionModel(
                        api: environment.api, symbol: symbol, hints: environment.hints)
                self.discussion = discussion
                async let posted: Void? = seed?.kind == .preIpo ? nil : discussion.load()
                await start()
                _ = await posted
                async let watched: Void = discussion.observe()
                await model?.observe()
                await watched
            }
            .onScreenVisibilityChange { visible in
                model?.setVisible(visible)
                discussion?.setVisible(visible)
            }
            .onChange(of: model?.detail?.priceMicros) { oldPrice, newPrice in
                guard let oldPrice, let newPrice, oldPrice != newPrice else { return }
                priceTick = .init(sequence: (priceTick?.sequence ?? 0) + 1, isUp: newPrice > oldPrice)
            }
    }

    @ViewBuilder
    private var content: some View {
        if let model {
            switch model.detailPhase {
            case .idle, .loading:
                if seed?.kind == .preIpo { preIpoPage(.loading, model: model) } else { loading }
            case .failed:
                if seed?.kind == .preIpo {
                    preIpoPage(.failed, model: model)
                } else {
                    AssetsLoadFailure(identifier: "asset-detail-failed") { Task { await model.start() } }
                        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
                        .monacoCanvas()
                }
            case .loaded:
                if let detail = model.detail {
                    if detail.kind == .preIpo {
                        preIpoPage(.loaded(detail), model: model)
                    } else {
                        loaded(detail, model: model)
                    }
                }
            }
        } else {
            loading
        }
    }

    private func preIpoPage(_ state: PreIpoPageState, model: AssetDetailClientModel) -> some View {
        let detail = model.detail
        return PreIpoDetailView(
            symbol: symbol, name: detail?.name ?? seed?.name ?? symbol,
            logoURL: detail?.market.logoURL ?? seed?.logoURL,
            state: state, held: model.heldRows, proposals: model.openProposals,
            openCabal: { environment.navigator.open(CabalRoute(id: $0), in: tab) },
            openProposal: { environment.navigator.open(ProposalRoute(proposalID: $0), in: tab) },
            propose: propose, retry: { Task { await model.start() } })
    }

    private var loading: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
                if let seed {
                    AssetDetailSeedHeader(symbol: symbol, seed: seed)
                    SkeletonCardBlock()
                } else {
                    AssetDetailHeroSkeleton()
                }
                MonacoRowSkeleton(rows: 4, markShape: .circle, hasTrailing: false)
                    .monacoBleed()
            }
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .padding(.top, MonacoTheme.Space.m)
        }
        .monacoCanvas()
        .accessibilityIdentifier("asset-detail-loading")
    }

    private func loaded(_ detail: AssetDetailPresentation, model: AssetDetailClientModel) -> some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: MonacoTheme.Space.sm, pinnedViews: .sectionHeaders) {
                AssetDetailHeader(
                    detail: detail, model: model,
                    scrub: AssetScrubHeader(chart: model.chart, index: scrubbedIndex), priceTick: priceTick
                )
                .id("header")
                AssetDetailChartSection(
                    model: model, traders: discussion?.traders ?? [], scrubbedIndex: $scrubbedIndex
                )
                .id("chart")
                Section {
                    switch pane {
                    case .discussion:
                        if let discussion { AssetDiscussion(model: discussion) }
                    case .about: about(detail, model: model)
                    }
                } header: {
                    MonacoUnderlineTabs(
                        AssetDetailPane.allCases, selection: $pane, identifier: { "asset-tab-\($0.rawValue)" },
                        label: \.title
                    )
                    .monacoUnderlineTabsPinned()
                }
            }
            .padding(.top, MonacoTheme.Space.s)
            .padding(.bottom, MonacoTheme.Space.l)
        }
        .onScrollGeometryChange(for: Bool.self) {
            $0.contentOffset.y + $0.contentInsets.top > Self.foldOffset
        } action: { _, folded in
            isTitleFolded = folded
        }
        .dockedComposer {
            AssetDetailActions(detail: detail, canSell: !model.heldRows.isEmpty, propose: propose)
                .padding(.top, MonacoTheme.Space.l)
                .padding(.bottom, MonacoTheme.Space.s)
                .background { MonacoDockFade(height: MonacoTheme.Space.l) }
        }
        .sampleScrollSections()
        .monacoCanvas()
        .foregroundStyle(MonacoTheme.primaryText)
        .monacoFrameStats("AssetDetail")
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("asset-detail-root")
    }

    private func about(_ detail: AssetDetailPresentation, model: AssetDetailClientModel) -> some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
            AssetAbout(detail: detail, day: model.day) { showsStatsInfo = true }
            AssetInYourCabals(
                held: model.heldRows, proposals: model.openProposals,
                openCabal: { environment.navigator.open(CabalRoute(id: $0), in: tab) },
                openProposal: { environment.navigator.open(ProposalRoute(proposalID: $0), in: tab) })
        }
    }

    @ToolbarContentBuilder private var toolbar: some ToolbarContent {
        if let detail = model?.detail, detail.kind != .preIpo {
            ToolbarItem(placement: .principal) {
                ViewThatFits(in: .horizontal) {
                    Text(barTitle(detail.name, detail))
                    Text(barTitle(detail.ticker, detail))
                }
                .font(MonacoTheme.Typo.headline.monospacedDigit())
                .foregroundStyle(MonacoTheme.primaryText)
                .lineLimit(1)
                .opacity(isTitleFolded ? 1 : 0)
                .accessibilityHidden(!isTitleFolded)
                .accessibilityIdentifier("asset-detail-bar-title")
            }
        }
        if model?.detail != nil {
            ToolbarItemGroup(placement: .topBarTrailing) {
                let isWatched = environment.watchlist.isWatched(symbol)
                MonacoGlassButton(
                    systemImage: isWatched ? "star.fill" : "star",
                    accessibilityLabel: isWatched ? "Remove from watchlist" : "Add to watchlist",
                    style: .quiet, placement: .toolbar, action: toggleWatch
                )
                .accessibilityAddTraits(isWatched ? .isSelected : [])
                .accessibilityIdentifier("asset-watch-star")
                MonacoGlassButton(
                    icon: .share, accessibilityLabel: "Share \(model?.detail?.name ?? symbol)", style: .quiet,
                    placement: .toolbar, action: share
                )
                .accessibilityIdentifier("asset-share")
            }
        }
    }

    private func barTitle(_ name: String, _ detail: AssetDetailPresentation) -> String {
        [name, detail.priceMicros.map { UsdAmountFormatter.format(micros: $0) }]
            .compactMap { $0 }.joined(separator: " · ")
    }

    private func toggleWatch() {
        Haptics.selection()
        switch environment.watchlist.toggle(symbol) {
        case .full: toasts.current = MonacoToast(message: WatchlistCopy.fullMessage)
        case .added: toasts.current = MonacoToast(message: "Added to your watchlist")
        case .removed: break
        }
    }

    private func share() {
        if let held = model?.heldRows.first {
            environment.navigator.open(ShareRoute(.position(cabalID: held.cabalID, symbol: symbol)), in: tab)
        } else {
            let name = model?.detail?.name ?? symbol
            SystemShare.present(SharePayload(title: "\(name) on Monaco", url: SharePayload.fallbackURL))
        }
    }

    private func propose(_ kind: ProposeKind) {
        AssetDetailBuyCTA.open(
            symbol: symbol, kind: kind, tab: tab, catalogName: model?.detail?.name,
            assetKind: model?.detail?.kind ?? .stock
        ) { environment.navigator.open($0, in: $1) }
    }

    private func start() async {
        if model == nil {
            model = AssetDetailClientModel(api: environment.api, symbol: symbol, hints: environment.hints)
        }
        await model?.start()
    }
}

enum AssetDetailPane: String, CaseIterable {
    case discussion, about

    var title: String { rawValue.capitalized }

    #if DEBUG
    @MainActor static var initial = AssetDetailPane.discussion
    #else
    static let initial = AssetDetailPane.discussion
    #endif
}

struct AssetScrubHeader: Equatable {
    let price: String
    let basisPoints: Int64?
    let caption: String

    init?(
        chart: AssetChartSeries?,
        index: Int?,
        locale: Locale = .autoupdatingCurrent,
        timeZone: TimeZone = .autoupdatingCurrent
    ) {
        guard let chart, let index, let point = chart.point(at: index) else { return nil }
        price = UsdAmountFormatter.format(micros: point.priceUsdcMicros)
        basisPoints = Self.basisPoints(from: chart.baselineUsdcMicros, to: point.priceUsdcMicros)
        caption = ChartScrubLabel.caption(
            for: Date(timeIntervalSince1970: TimeInterval(point.timestamp)),
            range: chart.range, intervalSeconds: chart.intervalSeconds, locale: locale, timeZone: timeZone)
    }

    private static func basisPoints(from first: Int64?, to value: Int64) -> Int64? {
        guard let first, first > 0 else { return nil }
        let (change, changeOverflow) = value.subtractingReportingOverflow(first)
        let (scaled, scaleOverflow) = change.multipliedReportingOverflow(by: 10_000)
        guard !changeOverflow, !scaleOverflow else { return nil }
        return scaled / first
    }
}
