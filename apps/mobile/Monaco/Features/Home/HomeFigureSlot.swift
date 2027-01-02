import MonacoAPI
import MonacoCore
import SwiftUI

enum HomeFigureSlot: HomeSection {
    static let isLive = true

    static func body(for context: Void) -> some View {
        HomeFigureView()
    }
}

struct HomeFigureView: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(PortfolioModel.self) private var portfolio: PortfolioModel?
    @Environment(\.homeReads) private var reads

    var body: some View {
        ZStack(alignment: .topLeading) {
            if reads?.plan.showsSharedRow == true {
                HomeSharedErrorState()
            } else {
                switch portfolio?.state ?? .loading {
                case .idle, .loading: HomeFigureSkeleton()
                case .failed: failed
                case .loaded: loaded
                }
            }
        }
        .animation(.easeOut(duration: MonacoTheme.Motion.press), value: HomeReadStatus(portfolio?.state ?? .loading))
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("home-portfolio")
        .onChange(of: HomeReadStatus(portfolio?.state ?? .loading), initial: true) { _, status in
            reads?.report(.portfolio, status)
        }
    }

    @ViewBuilder private var failed: some View {
        if reads.showsOwnRow(.portfolio) {
            MonacoErrorRow(thing: "your portfolio", identifier: "home-portfolio-failed") {
                Task { await portfolio?.load() }
            }
            .padding(.top, MonacoTheme.Space.m)
        }
    }

    @ViewBuilder private var loaded: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
            stale
            if let summary = portfolio?.summary, summary.isFirstUse {
                if summary.cash > 0 {
                    NavigationLink(value: AnyAppRoute(BalancesRoute())) { worth(summary.cash) }
                        .buttonStyle(.monacoPlain)
                }
            } else if let netWorth = portfolio?.netWorth {
                NavigationLink(value: AnyAppRoute(BalancesRoute())) { worth(netWorth) }.buttonStyle(.monacoPlain)
                line(netWorth)
            }
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .padding(.top, MonacoTheme.Space.s)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func worth(_ micros: Int64) -> some View {
        MonacoFigure(title: HomeFigureCopy.title, micros: micros, identifier: "home-portfolio-total")
            .accessibilityHint(HomeFigureCopy.sharesHint)
    }

    @ViewBuilder private var stale: some View {
        if portfolio?.isStale == true {
            TimelineView(.periodic(from: .now, by: 60)) { context in
                MonacoNotice(
                    .warn, title: PortfolioStaleCopy.title,
                    message: PortfolioStaleCopy.line(lastUpdated: portfolio?.lastUpdated, now: context.date)
                )
                .padding(.bottom, MonacoTheme.Space.m)
            }
            .accessibilityIdentifier("home-portfolio-stale")
        }
    }

    @ViewBuilder private func line(_ netWorth: Int64) -> some View {
        if let portfolio, let pnl = portfolio.pnl, let bps = portfolio.returnBps {
            let range = portfolio.shownRange
            let copy = HomeFigureCopy.line(pnlMicros: pnl, returnBps: bps, range: range)
            MonacoFigureChange(text: "\(copy.amount) \u{00B7} \(copy.percent)", direction: copy.direction)
                .accessibilityLabel(
                    HomeFigureCopy.spoken(netWorthMicros: netWorth, pnlMicros: pnl, returnBps: bps, range: range)
                )
                .accessibilityIdentifier("home-portfolio-chip")
        }
    }
}

struct HomeFigureSkeleton: View {
    var body: some View {
        MonacoFigureSkeleton()
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .padding(.top, MonacoTheme.Space.s)
            .accessibilityLabel("Loading your net worth")
            .accessibilityIdentifier("home-portfolio-loading")
    }
}
