import MonacoCore
import SwiftUI

struct HomeScreen: View {
    static let sections: [any HomeSection.Type] = [
        HomeFigureSlot.self,
        HomeChartSlot.self,
        HomeBalanceSlot.self,
        HomeFirstUseSlot.self,
        HomePendingVotesSlot.self,
        HomeStocksSlot.self,
        HomeCabalsSlot.self,
    ]

    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @Environment(ScreenRefresh.self) private var refresh: ScreenRefresh?
    @State private var portfolio: PortfolioModel?
    @State private var reads = HomeReads()
    @State private var voteNeeds = HomeVoteNeeds()
    let sections: [any HomeSection.Type]

    init(sections: [any HomeSection.Type] = Self.sections) {
        self.sections = sections
    }

    var body: some View {
        let sections = sections.map { $0.erased }
        let live = SectionStack<Void>.live(sections)
        Group {
            if live.isEmpty {
                NotMigratedView(screen: "Home")
                    .monacoCanvas()
            } else {
                SectionStack(context: (), sections: sections, spacing: MonacoTheme.Space.sm)
                    .environment(portfolio)
                    .environment(\.homeReads, reads)
                    .environment(\.homeVoteNeeds, voteNeeds)
            }
        }
        .task {
            let portfolio = preparedPortfolio()
            refresh?.register("home-portfolio") { await portfolio.load() }
            refresh?.register("home-portfolio-chart") { await portfolio.chart.refresh() }
            await withTaskGroup(of: Void.self) { group in
                group.addTask { await portfolio.load() }
                group.addTask { await portfolio.chart.load() }
            }
            let loadsChart = portfolio.summary.map { !$0.isFirstUse } ?? true
            await withTaskGroup(of: Void.self) { group in
                group.addTask { await portfolio.observe() }
                if loadsChart {
                    group.addTask { await portfolio.chart.observe() }
                }
            }
        }
        .onScreenVisibilityChange {
            portfolio?.setVisible($0)
            portfolio?.chart.setVisible($0)
        }
        .onChange(of: portfolio?.chart.toast) { _, message in
            guard let message else { return }
            toasts.current = MonacoToast(message: message)
            portfolio?.chart.dismissToast()
        }
        .onChange(of: portfolio?.toast) { _, message in
            guard let message else { return }
            toasts.current = MonacoToast(message: message)
            portfolio?.dismissToast()
        }
    }

    private func preparedPortfolio() -> PortfolioModel {
        if let portfolio { return portfolio }
        let created = PortfolioModel(api: environment.api, hints: environment.hints)
        portfolio = created
        return created
    }
}
