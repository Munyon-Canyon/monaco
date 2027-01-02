import MonacoAPI
import MonacoCore
import SwiftUI

enum HomeChartSlot: HomeSection {
    static let isLive = true

    static func body(for context: Void) -> some View {
        HomeChartView()
    }
}

struct HomeChartView: View {
    @Environment(PortfolioModel.self) private var portfolio: PortfolioModel?
    @Environment(\.homeReads) private var reads

    var body: some View {
        Group {
            if reads?.plan.showsSharedRow == true || portfolio?.summary?.isFirstUse == true {
                EmptyView()
            } else if isLoadingPortfolio {
                MonacoPerformanceChartSkeleton(identifier: "home-portfolio-chart-loading")
            } else if portfolio?.summary != nil {
                MonacoPerformanceChart(
                    model: portfolio?.chart, plot: .pnl, thing: "the chart", identifier: "home-pnl-chart",
                    statePrefix: "home-portfolio-chart", rangePrefix: "home-portfolio")
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("home-chart")
    }

    private var isLoadingPortfolio: Bool {
        switch portfolio?.state ?? .loading {
        case .idle, .loading: true
        case .loaded, .failed: false
        }
    }
}
