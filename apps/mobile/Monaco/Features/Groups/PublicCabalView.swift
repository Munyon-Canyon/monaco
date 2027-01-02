import MonacoAPI
import MonacoCore
import SwiftUI

struct PublicCabalView: View {
    let cabal: CabalModel
    var isPrivate = false
    var chart: ValueChartModel?
    let retry: () -> Void

    @Environment(\.dismiss) private var dismiss
    @Environment(\.cabalBarTop) private var barTop

    private static let faceSize: CGFloat = 36
    private static let chartHeight: CGFloat = 140
    private static let rulesShown = 3

    var body: some View {
        content
            .navigationTitle(cabal.cabal?.name ?? "")
            .navigationBarTitleDisplayMode(.inline)
            .monacoCanvas()
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("public-cabal")
    }

    @ViewBuilder private var content: some View {
        if isPrivate {
            EmptyState(
                title: "This cabal is private", message: "Private holdings and conversations are not visible.",
                actionTitle: "Back", actionIdentifier: "public-cabal-back", systemImage: MonacoIcon.lock.symbol
            ) { dismiss() }
            .frame(maxHeight: .infinity)
            .accessibilityIdentifier("public-cabal-private")
        } else {
            switch cabal.state {
            case .idle, .loading:
                PublicCabalSkeleton(barTop: barTop)
            case .failed:
                CabalFullScreenError(identifier: "public-cabal-failed", retry: retry)
            case .loaded(let loaded):
                loadedContent(loaded)
            }
        }
    }

    private func loadedContent(_ loaded: Components.Schemas.Cabal) -> some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                identity(loaded)
                returnsBlock
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                    .padding(.top, MonacoTheme.Space.l)
                MonacoPerformanceChart(
                    model: chart, plot: .pnl, thing: "the chart", identifier: "public-cabal-chart",
                    statePrefix: "public-cabal-chart", rangePrefix: "public-cabal-range", height: Self.chartHeight)
                rules(loaded)
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                    .padding(.top, MonacoTheme.Space.m)
            }
            .padding(.bottom, MonacoTheme.Space.m)
        }
        .refreshable { retry() }
        .safeAreaInset(edge: .bottom) { BottomCTA { cta(loaded) } }
    }

    private func identity(_ loaded: Components.Schemas.Cabal) -> some View {
        VStack(spacing: MonacoTheme.Space.sm) {
            CabalHeroCover(cabal: loaded, style: .bannerLook)
                .padding(.top, -barTop)
            Text(loaded.name)
                .font(MonacoTheme.Typo.nameplate)
                .foregroundStyle(MonacoTheme.primaryText)
                .multilineTextAlignment(.center)
                .fixedSize(horizontal: false, vertical: true)
                .padding(.horizontal, MonacoTheme.Space.gutter)
                .padding(.top, -CabalBannerMetrics.tallNameOverlap)
                .accessibilityAddTraits(.isHeader)
                .accessibilityIdentifier("cabal-header-name")
                .background {
                    GeometryReader { proxy in
                        Color.clear.preference(key: CabalHeaderNameBottom.self, value: proxy.frame(in: .global).maxY)
                    }
                }
            MonacoFaceStack(
                members: loaded.members.map {
                    .init(id: $0.userId, displayName: $0.displayName, photoURL: $0.photoUrl)
                },
                total: Int(loaded.memberCount), size: Self.faceSize
            )
            .accessibilityIdentifier("cabal-member-count")
        }
        .frame(maxWidth: .infinity)
    }

    private var returnsBlock: some View {
        let returns = CabalPublicReturn(chart?.curve)
        return VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
            Text((chart?.shownRange ?? .oneMonth).profitTitle)
                .font(MonacoTheme.Typo.subhead)
                .foregroundStyle(MonacoTheme.secondaryText)
            switch returns {
            case .value(let percent, let pnl, let direction):
                ViewThatFits(in: .horizontal) {
                    HStack(spacing: MonacoTheme.Space.sm) {
                        figure(pnl, direction)
                        PercentChip(text: percent)
                    }
                    VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
                        figure(pnl, direction)
                        PercentChip(text: percent)
                    }
                }
            case .none, .pending:
                Text("\u{2014}")
                    .moneyFont(.home, scale: PublicFigureMetrics.scale)
                    .foregroundStyle(MonacoTheme.secondaryText)
                    .accessibilityLabel("Profit unavailable")
                    .accessibilityIdentifier("public-cabal-pnl")
                if returns == .none {
                    Text(CabalCopy.noReturnYet)
                        .font(MonacoTheme.Typo.caption)
                        .foregroundStyle(MonacoTheme.secondaryText)
                        .accessibilityIdentifier("public-cabal-no-return")
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func figure(_ pnl: String, _ direction: PortfolioSummary.Direction) -> some View {
        Text(pnl)
            .moneyFigure(.home, scale: PublicFigureMetrics.scale)
            .foregroundStyle(direction.pnlTone.color)
            .lineLimit(1)
            .accessibilityLabel(PnLSpeech.dollars(pnl))
            .accessibilityIdentifier("public-cabal-pnl")
    }

    private func rules(_ loaded: Components.Schemas.Cabal) -> some View {
        let facts = CabalRulesRows.facts(loaded).prefix(Self.rulesShown)
        return VStack(alignment: .leading, spacing: 0) {
            MonacoSectionHeader("Rules")
            MonacoCard(style: .inset) {
                MonacoKeyRows {
                    ForEach(Array(facts.enumerated()), id: \.offset) { index, fact in
                        ReceiptLine(label: fact.title, value: .words(fact.value), isLast: index == facts.count - 1)
                    }
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("public-cabal-rules")
    }

    @ViewBuilder private func cta(_ loaded: Components.Schemas.Cabal) -> some View {
        if loaded.me != nil {
            Button("Open your cabal", action: retry)
                .buttonStyle(.monacoPrimary)
                .accessibilityIdentifier("public-cabal-open")
        } else {
            CabalJoinSection(cabalID: loaded.id)
                .padding(.horizontal, -MonacoTheme.Space.gutter)
        }
    }
}

private enum PublicFigureMetrics {
    static let scale: CGFloat = 0.85
}

private struct PercentChip: View {
    let text: String

    private static let wash = 0.14

    var body: some View {
        Text(text)
            .moneyFigure(.caption)
            .foregroundStyle(MonacoTheme.signed(text))
            .lineLimit(1)
            .padding(.horizontal, MonacoTheme.Space.sm)
            .padding(.vertical, MonacoTheme.Space.xs)
            .background(MonacoTheme.signed(text).opacity(Self.wash), in: Capsule())
            .accessibilityLabel(PnLSpeech.percent(text))
            .accessibilityIdentifier("public-cabal-return")
    }
}

private struct PublicCabalSkeleton: View {
    let barTop: CGFloat

    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
            SkeletonBlock(height: MonacoTheme.Size.banner, radius: 0)
                .padding(.top, -barTop)
            VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
                SkeletonBar()
                SkeletonBar()
                SkeletonCardBlock()
            }
            .padding(.horizontal, MonacoTheme.Space.gutter)
            Spacer(minLength: 0)
        }
        .accessibilityElement()
        .accessibilityLabel("Loading this cabal")
        .accessibilityIdentifier("public-cabal-loading")
    }
}
