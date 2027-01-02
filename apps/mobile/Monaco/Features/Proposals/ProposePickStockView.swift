import MonacoAPI
import MonacoAnalytics
import MonacoCore
import SwiftUI

struct ProposePickStockView: View {
    @State private var cabalID: String
    @State private var side: ProposeStart
    @State private var query: String
    private let makeModel: @MainActor (AppEnvironment) -> MonacoCore.StocksTabModel

    init(
        cabalID: String, start: ProposeStart = .buy, initialQuery: String = "",
        makeModel: @escaping @MainActor (AppEnvironment) -> MonacoCore.StocksTabModel = ProposePickStockView.liveModel
    ) {
        _cabalID = State(initialValue: cabalID)
        _side = State(initialValue: start)
        _query = State(initialValue: initialQuery)
        self.makeModel = makeModel
    }

    var body: some View {
        CabalPotModelHost(cabalID: cabalID) { pot in
            ProposePickStockContent(
                cabalID: cabalID, pot: pot, side: $side, query: $query, makeModel: makeModel
            ) { cabalID = $0 }
        }
        .id(cabalID)
        .monacoCanvas()
        .monacoTabBarHidden()
        .navigationBarBackButtonHidden()
        .navigationBarTitleDisplayMode(.inline)
        .analyticsScreen("propose", step: .propose(.proposeOpened))
    }

    static func liveModel(_ environment: AppEnvironment) -> MonacoCore.StocksTabModel {
        MonacoCore.StocksTabModel(api: environment.api, hints: environment.hints, clock: ContinuousClock())
    }
}

private struct ProposePickStockContent: View {
    let cabalID: String
    let pot: CabalPotModel?
    @Binding var side: ProposeStart
    @Binding var query: String
    let makeModel: @MainActor (AppEnvironment) -> MonacoCore.StocksTabModel
    let changeCabal: (String) -> Void

    @Environment(AppEnvironment.self) private var environment
    @Environment(\.hostMainTab) private var hostMainTab
    @State private var model: MonacoCore.StocksTabModel?
    @State private var context = MonacoCore.ProposeCabalContext()
    @State private var logos: [String: URL] = [:]
    @State private var pickedStock: ProposeStock?
    @State private var pickedHolding: ProposeHolding?
    @State private var showsCabals = false

    private var isSearching: Bool { !query.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }

    var body: some View {
        content
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    cabalPill.fixedSize().id([context.name, pot?.summary?.cash])
                }
                .withoutGlass()
                ToolbarItem(placement: .topBarTrailing) {
                    MonacoGlassButton(systemImage: "xmark", accessibilityLabel: "Close", action: close)
                        .accessibilityIdentifier("propose-close")
                }
                .withoutGlass()
            }
            .navigationDestination(item: $pickedStock) { stock in
                ProposeAmountScreen(
                    service: MonacoCore.LiveProposeService(api: environment.api), cabalID: cabalID, stock: stock,
                    bestChains: environment.bestChains)
            }
            .navigationDestination(item: $pickedHolding) { holding in
                ProposeAmountScreen(
                    service: MonacoCore.LiveProposeService(api: environment.api), cabalID: cabalID,
                    stock: ProposeStock(holding: holding, logoURL: logos[holding.symbol]), trade: .sell(holding))
            }
            .sheet(isPresented: $showsCabals) {
                ProposeCabalSheet(opensOnlyCabal: false) { id in
                    showsCabals = false
                    if let id, id != cabalID { changeCabal(id) }
                }
            }
            .task {
                let model = self.model ?? makeModel(environment)
                self.model = model
                if isSearching { model.setQuery(query) }
                if model.all.rows.isEmpty { await model.loadPicker() }
            }
            .task { await context.load(api: environment.api, cabalID: cabalID) }
            .task(id: pot?.summary?.sellable) {
                guard let holdings = pot?.summary?.sellable else { return }
                logos = await environment.assetLogos.logos(for: holdings.map(\.symbol))
            }
            .onChange(of: query) { _, query in model?.setQuery(query) }
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("propose-pick-stock")
    }

    private func close() {
        environment.navigator.closeProposeFlow(in: hostMainTab ?? environment.navigator.selectedTab)
    }

    private var cabalPill: some View {
        Button {
            showsCabals = true
        } label: {
            HStack(spacing: MonacoTheme.Space.s) {
                CabalMark(
                    groupId: cabalID, name: context.name ?? "", size: Self.crest, pictureUrl: context.pictureURL)
                Text(context.name ?? " ").lineLimit(1)
                if let cash = pot?.summary?.cash {
                    Text(ProposeFlowCopy.trimmingCents(cash)).foregroundStyle(MonacoTheme.secondaryText).monacoPrivate()
                }
                Image(systemName: "chevron.down").font(MonacoTheme.Typo.tab)
            }
        }
        .buttonStyle(.monacoCompact)
        .accessibilityHint("Changes the cabal")
        .accessibilityIdentifier("propose-cabal")
    }

    private static let crest: CGFloat = 24

    @ViewBuilder private var content: some View {
        switch context.standing {
        case .notMember:
            EmptyState(
                title: ProposeFlowCopy.joinFirstTitle, message: ProposeFlowCopy.joinFirstMessage,
                systemImage: MonacoIcon.lock.symbol)
        case .member:
            EmptyState(title: ProposeFlowCopy.onlyVoters, systemImage: MonacoIcon.lock.symbol)
        case .unknown, .voter:
            ScrollView {
                VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
                    MonacoSegmented(
                        [ProposeStart.buy, .sell], selection: $side, identifier: { "propose-kind-\($0)" },
                        label: { $0 == .buy ? "Buy" : "Sell" }
                    )
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                    switch side {
                    case .buy: stocks
                    case .sell: holdings
                    }
                }
                .padding(.vertical, MonacoTheme.Space.s)
            }
            .scrollDismissesKeyboard(.immediately)
        }
    }

    @ViewBuilder private var stocks: some View {
        MonacoSearchField(placeholder: ProposeFlowCopy.buySearchPlaceholder, text: $query)
            .padding(.horizontal, MonacoTheme.Space.gutter)
        if let model {
            if isSearching {
                searchResults(model)
            } else {
                browse(model)
            }
        } else {
            MonacoRowSkeleton(rows: 6, markShape: .squircle(size: MonacoRowLayout.baseMarkSize), hasTrailing: true)
        }
    }

    @ViewBuilder private func searchResults(_ model: MonacoCore.StocksTabModel) -> some View {
        switch model.search.phase {
        case .idle, .loading:
            MonacoRowSkeleton(rows: 4, markShape: .squircle(size: MonacoRowLayout.baseMarkSize), hasTrailing: true)
        case .failed:
            EmptyState.loadFailed(identifier: "propose-buy-stock-error") { model.setQuery(query) }
        case .loaded:
            if model.searchResults.isEmpty {
                Text(ProposeFlowCopy.noStocksMessage)
                    .font(MonacoTheme.Typo.body)
                    .foregroundStyle(MonacoTheme.secondaryText)
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                    .accessibilityIdentifier("propose-no-stocks")
            } else {
                rows(model.searchResults, model: model)
            }
        }
    }

    @ViewBuilder private func browse(_ model: MonacoCore.StocksTabModel) -> some View {
        if !model.all.rows.isEmpty {
            rail("Popular", "propose-popular", model.stocks.rows)
            rail("Big movers today", "propose-movers", model.movers)
        }
        VStack(alignment: .leading, spacing: 0) {
            MonacoSectionHeader("All stocks").padding(.horizontal, MonacoTheme.Space.gutter)
            if !model.all.rows.isEmpty {
                rows(model.all.rows, model: model)
            } else if case .failed = model.all.phase {
                EmptyState.loadFailed(identifier: "propose-buy-stock-error") { Task { await model.loadPicker() } }
            } else if case .loaded = model.all.phase {
                EmptyState(title: ProposeFlowCopy.noStocksToBuy, systemImage: MonacoIcon.markets.symbol)
            } else {
                MonacoRowSkeleton(rows: 6, markShape: .squircle(size: MonacoRowLayout.baseMarkSize), hasTrailing: true)
            }
        }
    }

    @ViewBuilder private func rail(_ title: String, _ identifier: String, _ assets: [MarketAsset]) -> some View {
        let choices = Array(assets.filter(ProposeBuyStockSelection.canSelect).prefix(Self.railLimit))
        if !choices.isEmpty {
            MarketsTileRail(title: title, identifier: identifier, assets: choices, open: pick)
        }
    }

    private static let railLimit = 10

    private func rows(_ assets: [MarketAsset], model: MonacoCore.StocksTabModel) -> some View {
        let assets = assets.pausedLast
        return LazyVStack(spacing: 0) {
            ForEach(assets) { asset in
                let canSelect = ProposeBuyStockSelection.canSelect(asset)
                MarketsWatchRow(
                    asset: asset, subline: ProposeBuyStockSelection.unavailableHint(asset) ?? asset.ticker,
                    isLast: asset.id == assets.last?.id, identifier: "propose-buy-stock-\(asset.symbol)", open: pick
                )
                .disabled(!canSelect)
                .opacity(canSelect ? 1 : 0.45)
                .accessibilityActivationPoint(.center)
                .onAppear {
                    if asset.id == assets.last?.id { Task { await model.loadMore() } }
                }
            }
        }
    }

    private func pick(_ asset: MarketAsset) {
        ProposeBuyStockSelection.select(asset) { pickedStock = $0 }
    }

    @ViewBuilder private var holdings: some View {
        switch pot?.state ?? .loading {
        case .idle, .loading:
            MonacoRowSkeleton(rows: 3, markShape: .squircle(size: MonacoRowLayout.baseMarkSize), hasTrailing: true)
        case .failed:
            EmptyState.loadFailed(identifier: "propose-sell-error") { Task { await pot?.load() } }
        case .loaded(let summary):
            if summary.sellable.isEmpty {
                EmptyState(
                    title: ProposeFlowCopy.noHoldingsToSell, message: ProposeFlowCopy.noPositionsMessage,
                    systemImage: MonacoIcon.wallet.symbol)
            } else {
                let holdings = summary.sellable.sorted { $0.totalValueMicros > $1.totalValueMicros }
                VStack(spacing: 0) {
                    ForEach(holdings) { holding in
                        holdingRow(holding, isLast: holding.id == holdings.last?.id)
                    }
                }
            }
        }
    }

    private func holdingRow(_ holding: ProposeHolding, isLast: Bool) -> some View {
        Button {
            pickedHolding = holding
        } label: {
            MonacoRow(title: holding.name, subtitle: holding.heldQuantity, isLast: isLast, isPrivate: true) {
                StockMark(
                    symbol: holding.symbol, displayName: holding.name, assetKind: holding.kind,
                    size: MonacoRowLayout.baseMarkSize, logoURL: logos[holding.symbol])
            } trailing: {
                if holding.totalValueMicros > 0 {
                    MoneyText(micros: holding.totalValueMicros, style: .row)
                } else {
                    Text("No price").font(MonacoTheme.Typo.subhead).foregroundStyle(MonacoTheme.secondaryText)
                }
            }
        }
        .buttonStyle(.monacoRow)
        .accessibilityIdentifier("propose-sell-\(holding.symbol)")
    }
}

enum ProposeBuyStockSelection {
    static func canSelect(_ asset: MarketAsset) -> Bool {
        asset.isTradable && asset.isQuotable
    }

    static func unavailableHint(_ asset: MarketAsset) -> String? {
        guard !canSelect(asset) else { return nil }
        return asset.isTradable ? "No price right now" : "Not tradable"
    }

    static func select(_ asset: MarketAsset, pick: (ProposeStock) -> Void) {
        guard canSelect(asset) else { return }
        pick(
            ProposeStock(
                symbol: asset.symbol, name: asset.name, priceMicros: asset.priceMicros,
                isTradable: asset.isTradable, isQuotable: asset.isQuotable, assetKind: asset.kind,
                logoURL: asset.logoURL
            ))
    }
}

extension ProposeStock {
    init(holding: ProposeHolding, logoURL: URL? = nil) {
        self.init(
            symbol: holding.symbol, name: holding.name, priceMicros: holding.priceMicros, assetKind: holding.kind,
            logoURL: logoURL)
    }
}
