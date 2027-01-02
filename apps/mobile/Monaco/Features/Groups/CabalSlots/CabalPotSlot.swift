import MonacoAPI
import MonacoCore
import SwiftUI

enum CabalPotSlot: CabalSection {
    static let isLive = true

    static func body(for context: CabalContext) -> some View {
        CabalPotModelHost(cabalID: context.cabalID) { model in
            CabalSetupReader { setup in
                if !CabalSetup.isBare(setup) {
                    CabalTreasuryFigure(model: model, cabalID: context.cabalID)
                }
            }
        }
    }
}

struct CabalTreasuryFigure: View {
    let model: CabalPotModel?
    let cabalID: String

    @Environment(AppEnvironment.self) private var environment
    @Environment(\.hostMainTab) private var hostMainTab
    @Environment(\.cabalValueChart) private var chart

    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.sm) {
            figure
                .padding(.horizontal, MonacoTheme.Space.gutter)
            if case .loaded(let summary) = model?.state, summary.state == .invested {
                MonacoPerformanceChart(
                    model: chart, plot: .nav, thing: "the chart", identifier: "cabal-treasury-chart",
                    statePrefix: "cabal-chart", rangePrefix: "cabal-range")
            } else if case .loaded = model?.state {
                QuietChart(message: CabalTreasuryCopy.noPositions)
                    .accessibilityIdentifier("cabal-chart-quiet")
            } else {
                MonacoPerformanceChartSkeleton(identifier: "cabal-chart-loading", ranges: LeaderboardRange.cabalPeriods)
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("cabal-pot")
    }

    @ViewBuilder private var figure: some View {
        switch model?.state ?? .loading {
        case .idle, .loading:
            MonacoFigureSkeleton()
                .accessibilityLabel(CabalTreasuryCopy.loading)
                .accessibilityIdentifier("cabal-pot-loading")
        case .failed:
            MonacoErrorRow(thing: "the pot", identifier: "cabal-pot-failed", inset: false) {
                Task { await model?.load() }
            }
        case .loaded(let summary):
            let change = CabalHeaderCopy.treasuryChange(chart?.curve)
            Button {
                Haptics.selection()
                environment.navigator.open(
                    CabalTreasuryHistoryRoute(cabalID: cabalID), in: hostMainTab ?? environment.navigator.selectedTab)
            } label: {
                VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
                    MonacoFigure(title: "Treasury", micros: summary.potMicros, identifier: "cabal-pot-value")
                        .monacoPrivate()
                    if let change, change.direction != .flat {
                        MonacoFigureChange(text: change.text, direction: change.direction)
                            .monacoPrivate()
                            .accessibilityLabel(change.text)
                            .accessibilityIdentifier("cabal-pot-move")
                    } else {
                        Text(" ").font(MonacoTheme.Typo.headline).accessibilityHidden(true)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityHint(CabalTreasuryCopy.historyHint)
        }
    }
}

struct CabalPotModelHost<Content: View>: View {
    let cabalID: String
    var showsLogos = false
    @ViewBuilder let content: (CabalPotModel?) -> Content

    @Environment(AppEnvironment.self) private var environment
    @Environment(\.cabalRetry) private var retry
    @Environment(\.cabalPotModel) private var shared
    @State private var model: CabalPotModel?

    var body: some View {
        content(shared ?? model)
            .task(id: retry.tick) {
                guard shared == nil else { return }
                let model = self.model ?? makeModel()
                self.model = model
                await model.load()
                await model.observe()
            }
            .onScreenVisibilityChange { model?.setVisible($0) }
    }

    private func makeModel() -> CabalPotModel {
        CabalPotModel(
            cabalID: cabalID, api: environment.api, hints: environment.hints,
            logoStore: showsLogos ? environment.assetLogos : nil)
    }
}

#if DEBUG
final class CabalPotSampleHarnessEntry: SampleHarnessEntry {
    @MainActor
    override class func root(arguments: [String], auth _: PrivyAuthService) -> AnyView? {
        guard let flag = arguments.firstIndex(of: "-cabalPotHarness") else { return nil }
        let mode = arguments.indices.contains(flag + 1) ? arguments[flag + 1] : "invested"
        return AnyView(CabalPotHarnessScreen(pot: fixture(mode)))
    }

    private static func fixture(_ mode: String) -> Components.Schemas.CabalPot {
        switch mode {
        case "cashOnly": .sampleCashOnly
        case "zero": .sampleZero
        case "outsider": .sampleOutsider
        default: .sampleInvested
        }
    }
}

private struct CabalPotHarnessScreen: View {
    let pot: Components.Schemas.CabalPot

    @State private var model: CabalPotModel?
    @State private var path: [AnyAppRoute] = []

    var body: some View {
        NavigationStack(path: $path) {
            ScrollView {
                SectionStackLayout(spacing: CabalPageMetrics.spacing) {
                    CabalTreasuryFigure(model: model, cabalID: pot.cabalId)
                    CabalTreasuryBody(model: model, cabalID: pot.cabalId) { path.append(AnyAppRoute($0)) }
                }
                .padding(.top, MonacoTheme.Space.gutter + CabalPageMetrics.spacing)
            }
            .monacoCanvas()
            .navigationDestination(for: AnyAppRoute.self) { $0.destination() }
            .task {
                let created = model ?? CabalPotModel.preview(pot)
                model = created
                await created.load()
            }
        }
    }
}
#endif
