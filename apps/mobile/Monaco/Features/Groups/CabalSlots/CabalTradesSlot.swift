import MonacoAPI
import MonacoCore
import SwiftUI

enum CabalTradesSlot: CabalSection {
    static let isLive = true
    static let shown = 5

    static func body(for context: CabalContext) -> some View {
        CabalTrades(cabalID: context.cabalID)
    }
}

struct CabalTrades: View {
    let cabalID: String

    @Environment(AppEnvironment.self) private var environment
    @Environment(\.hostMainTab) private var hostMainTab
    @Environment(ScreenRefresh.self) private var refresh: ScreenRefresh?
    @State private var model: ProposalListModel?
    @State private var assets = CabalProposalAssets()

    private var rows: [CabalTradeRow] {
        Array((model?.pager.items ?? []).compactMap { CabalTradeRow($0, now: .now) }.prefix(CabalTradesSlot.shown))
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if !rows.isEmpty {
                MonacoSectionHeader(
                    "Trades", trailing: "See all", actionIdentifier: "cabal-trades-see-all"
                ) { open(CabalTreasuryHistoryRoute(cabalID: cabalID)) }
                .linkAction()
                .padding(.horizontal, MonacoTheme.Space.gutter)
                MonacoGroupedList {
                    ForEach(rows) { row in
                        Button {
                            Haptics.selection()
                            open(ProposalRoute(proposalID: row.id))
                        } label: {
                            MonacoRow(title: row.title, subtitle: row.detail, isLast: row.id == rows.last?.id) {
                                StockMark(
                                    symbol: row.symbol, displayName: assets.byTicker[row.symbol]?.displayName ?? "",
                                    size: MonacoRowLayout.baseMarkSize, logoURL: assets.byTicker[row.symbol]?.logoURL
                                )
                                .monacoResultBadge(isDone: row.isDone)
                            } trailing: {
                                if let amount = row.amount {
                                    Text(amount)
                                        .moneyFigure(.row)
                                        .foregroundStyle(MonacoTheme.ink)
                                        .lineLimit(1)
                                        .monacoPrivate()
                                }
                            }
                        }
                        .buttonStyle(.monacoRow)
                        .accessibilityIdentifier("cabal-trade-\(row.id)")
                    }
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("cabal-trades")
        .task {
            let model = preparedModel()
            refresh?.register("cabal-trades") { await model.refresh() }
            await model.load()
        }
        .task(id: rows.map(\.symbol)) {
            await assets.load(symbols: rows.map(\.symbol), repository: ProposalsRepository(api: environment.api))
        }
        .task { await preparedModel().observe(cabalID: cabalID) }
        .onScreenVisibilityChange { model?.setVisible($0) }
    }

    private func open(_ route: any AppRoute) {
        environment.navigator.open(route, in: hostMainTab ?? environment.navigator.selectedTab)
    }

    private func preparedModel() -> ProposalListModel {
        if let model { return model }
        let created = ProposalListModel(
            cabalID: cabalID, filter: .closed, repository: ProposalsRepository(api: environment.api),
            hints: environment.hints)
        model = created
        return created
    }
}
