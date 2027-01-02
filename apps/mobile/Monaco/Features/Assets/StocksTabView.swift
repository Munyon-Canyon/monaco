import MonacoAPI
import MonacoCore
import SwiftUI

struct StocksTabView: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @State private var model: MonacoCore.StocksTabModel?
    @State private var held: HeldModel?
    @State private var screenVisible = true
    @State private var query: String
    @State private var hidesTabBar = false
    private let makeModel: @MainActor (AppEnvironment) -> MonacoCore.StocksTabModel
    private let makeHeld: @MainActor (AppEnvironment) -> HeldModel

    #if DEBUG
    @MainActor static var sampleBrowse = MonacoCore.StocksTabModel.Browse.all
    #endif

    init(
        query: String = "",
        makeModel: @escaping @MainActor (AppEnvironment) -> MonacoCore.StocksTabModel = StocksTabView.liveModel,
        makeHeld: @escaping @MainActor (AppEnvironment) -> HeldModel = StocksTabView.liveHeld
    ) {
        _query = State(initialValue: query)
        self.makeModel = makeModel
        self.makeHeld = makeHeld
    }

    var body: some View {
        ZStack {
            if let model, let held {
                StocksTabScreen(
                    model: model, held: held, query: $query, hidesTabBar: $hidesTabBar, open: openAsset,
                    openSymbol: openSymbol,
                    openWatchlist: { environment.navigator.open(WatchlistRoute(), in: .stocks) })
            } else {
                ScrollView { MarketsLoading() }
            }
        }
        .monacoTopLevelHeader(title: StocksTab.title)
        .toolbar(query.isEmpty ? .automatic : .hidden, for: .navigationBar)
        .monacoTabBarHidden(hidesTabBar)
        .toolbar {
            if query.isEmpty, let model {
                ToolbarItem(placement: .topBarTrailing) {
                    MarketsMenu(browse: model.browse) { next in
                        Task { await model.show(next) }
                    } openList: { order in
                        environment.navigator.open(MarketsListRoute(order: order), in: .stocks)
                    }
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("assets-root")
        .task { await start() }
        .onScreenVisibilityChange {
            model?.setVisible($0)
            screenVisible = $0
            syncHeldVisibility()
        }
        .onChange(of: model?.failureTick) { _, _ in
            guard let error = model?.lastError else { return }
            toasts.show(error)
        }
        .onChange(of: held?.failureTick) { _, _ in
            guard let error = held?.lastError else { return }
            toasts.show(error)
        }
        .onChange(of: model?.browse) { _, next in
            guard next == .held else { return syncHeldVisibility() }
            Task {
                await held?.load()
                syncHeldVisibility()
            }
        }
        .onChange(of: environment.watchlist.symbols) { _, _ in
            Task { await model?.watchlistChanged() }
        }
    }

    private func start() async {
        let created = preparedModel()
        let heldModel = preparedHeld()
        if !query.isEmpty {
            created.setQuery(query)
        } else if created.rows.isEmpty {
            await created.loadMarkets()
        }
        #if DEBUG
        if Self.sampleBrowse != .all { await created.show(Self.sampleBrowse) }
        #endif
        async let heldWatch: Void = heldModel.observe()
        await created.observe()
        await heldWatch
    }

    private func syncHeldVisibility() {
        held?.setVisible(screenVisible && model?.browse == .held)
    }

    private func preparedHeld() -> HeldModel {
        if let held { return held }
        let created = makeHeld(environment)
        created.setVisible(false)
        held = created
        return created
    }

    private func preparedModel() -> MonacoCore.StocksTabModel {
        if let model { return model }
        let created = makeModel(environment)
        model = created
        return created
    }

    static func liveModel(_ environment: AppEnvironment) -> MonacoCore.StocksTabModel {
        MonacoCore.StocksTabModel(
            api: environment.api, hints: environment.hints, clock: ContinuousClock(),
            watchlist: environment.watchlist)
    }

    static func liveHeld(_ environment: AppEnvironment) -> HeldModel {
        HeldModel(api: environment.api, hints: environment.hints, clock: ContinuousClock())
    }

    private func openAsset(_ asset: MarketAsset) {
        Haptics.selection()
        environment.navigator.open(AssetRoute(symbol: asset.symbol, seed: AssetSeed(asset)), in: .stocks)
    }

    private func openSymbol(_ symbol: String) {
        Haptics.selection()
        environment.navigator.open(AssetRoute(symbol: symbol), in: .stocks)
    }
}

private struct StocksTabScreen: View {
    let model: MonacoCore.StocksTabModel
    let held: HeldModel
    @Binding var query: String
    @Binding var hidesTabBar: Bool
    let open: (MarketAsset) -> Void
    let openSymbol: (String) -> Void
    let openWatchlist: () -> Void

    @State private var showsPreIpoInfo = false
    @State private var foundNothing = false
    @FocusState private var fieldFocused: Bool

    private var isSearching: Bool { !query.isEmpty }

    var body: some View {
        content
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
            .monacoCanvas()
            .foregroundStyle(MonacoTheme.primaryText)
            .onChange(of: query) { _, value in model.setQuery(value) }
            .onChange(of: isSearching && (fieldFocused || !foundNothing), initial: true) { _, hides in
                hidesTabBar = hides
            }
            .sheet(isPresented: $showsPreIpoInfo) { MarketsPreIpoInfoSheet() }
    }

    @ViewBuilder private var content: some View {
        if !isSearching, case .failed = pagePhase {
            AssetsLoadFailure(identifier: "assets-failed") { Task { await model.loadMarkets() } }
        } else {
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    MonacoSearchField(placeholder: "Search stocks", text: $query)
                        .focused($fieldFocused)
                        .padding(.horizontal, MonacoTheme.Space.gutter)
                        .padding(.top, isSearching ? MonacoTheme.Space.s : 0)
                    if isSearching {
                        MarketsSearch(model: model, query: query, foundNothing: $foundNothing, open: open)
                    } else {
                        browse.padding(.top, MonacoTheme.Space.s)
                    }
                }
                .padding(.bottom, MonacoTheme.Space.homeClear)
            }
            .scrollDismissesKeyboard(.interactively)
            .refreshable {
                if model.browse == .held {
                    await held.load()
                } else {
                    await model.loadMarkets()
                }
            }
            .accessibilityIdentifier(isSearching ? "assets-grid-search" : "assets-grid")
        }
    }

    private var pagePhase: MonacoCore.StocksTabModel.Phase {
        switch model.browse {
        case .all: model.all.rows.isEmpty ? model.all.phase : .loaded
        case .preIpo: model.preIpo.rows.isEmpty ? model.preIpo.phase : .loaded
        case .watchlist, .held: .loaded
        }
    }

    @ViewBuilder private var browse: some View {
        switch model.browse {
        case .all where pagePhase != .loaded: MarketsLoading()
        case .all: everything
        case .watchlist:
            MarketsWatchlistSection(
                model: model, rows: model.watchlistRows, open: open, openSymbol: openSymbol, manage: openWatchlist)
        case .preIpo where pagePhase != .loaded:
            MonacoRowSkeleton(rows: 6, markShape: .squircle(size: MarketsRowMetrics.logo))
        case .preIpo: preIpo
        case .held: MarketsHeldList(model: held, openSymbol: openSymbol)
        }
    }

    @ViewBuilder private var everything: some View {
        if model.all.rows.isEmpty {
            EmptyState(title: "No stocks to show", systemImage: MonacoIcon.markets.symbol)
                .accessibilityIdentifier("assets-empty")
        } else {
            VStack(alignment: .leading, spacing: MonacoTheme.Space.l) {
                if !model.stocksPreview.isEmpty {
                    MarketsTileRail(
                        title: "Popular", identifier: "markets-popular", assets: model.stocksPreview, open: open)
                }
                if !model.moverPreview.isEmpty {
                    MarketsTileRail(
                        title: "Big movers today", identifier: "markets-mover", assets: model.moverPreview, open: open)
                }
                MarketsStocksSection(rows: model.all.rows, open: open, onLastAppear: loadMore)
            }
        }
    }

    @ViewBuilder private var preIpo: some View {
        if model.preIpo.rows.isEmpty {
            EmptyState(title: "No Pre-IPO companies yet", systemImage: MonacoIcon.markets.symbol)
                .accessibilityIdentifier("assets-empty")
        } else {
            MarketsPreIpoSection(
                rows: model.preIpo.rows, open: open, info: { showsPreIpoInfo = true }, onLastAppear: loadMore)
        }
    }

    private func loadMore() {
        guard model.hasMore else { return }
        Task { await model.loadMore() }
    }
}
