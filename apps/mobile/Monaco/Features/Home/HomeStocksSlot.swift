import MonacoAPI
import MonacoCore
import SwiftUI

enum HomeStocksSlot: HomeSection {
    static let isLive = true

    static func body(for context: Void) -> some View {
        HomeStocks()
    }
}

private struct HomeStocks: View {
    private static let shownStocks = 4

    @Environment(AppEnvironment.self) private var environment
    @Environment(PortfolioModel.self) private var portfolio: PortfolioModel?
    @Environment(ScreenRefresh.self) private var refresh: ScreenRefresh?
    @Environment(\.homeReads) private var reads
    @State private var model: HeldModel?

    private var rows: [HeldRowFacts] {
        guard case .loaded(let list) = model?.state else { return [] }
        return Array(list.rows.prefix(Self.shownStocks))
    }

    var body: some View {
        let gate = HomeGate(portfolio: portfolio, reads: reads, balance: environment.balance.state)
        let hidden = rows.isEmpty || !gate.shows { _ in true }
        VStack(alignment: .leading, spacing: 0) {
            MonacoSectionHeader("Held by your cabals", trailing: "See all", actionIdentifier: "home-stocks-see-all") {
                environment.navigator.selectedTab = .stocks
            }
            .padding(.horizontal, MonacoTheme.Space.gutter)
            ForEach(rows) { row in
                MarketsHeldRow(row: row, isLast: row.id == rows.last?.id) { symbol in
                    environment.navigator.open(AssetRoute(symbol: symbol), in: .home)
                }
            }
        }
        .padding(.top, hidden ? 0 : MonacoTheme.Space.m)
        .homeSlotHidden(hidden)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("home-stocks")
        .task {
            let model =
                self.model ?? HeldModel(api: environment.api, hints: environment.hints, clock: ContinuousClock())
            self.model = model
            refresh?.register("home-stocks") { await model.load() }
            await model.load()
            await model.observe()
        }
        .onScreenVisibilityChange { model?.setVisible($0) }
    }
}
