import MonacoCore
import SwiftUI

enum AssetDetailMetrics {
    static let chartHeight: CGFloat = 190
    static let face: CGFloat = 36
    static let faceLift: CGFloat = 30
}

struct AssetDetailChartSection: View {
    let model: AssetDetailClientModel
    let traders: [AssetTrader]
    @Binding var scrubbedIndex: Int?

    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.sm) {
            content
            MonacoRangeChips(
                ranges: AssetChartRange.stockPage, selection: model.selectedRange, identifierPrefix: "asset-range",
                label: { $0.label },
                onSelect: { range in
                    scrubbedIndex = nil
                    Task { await model.loadChart(range: range) }
                }
            )
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("asset-chart-ranges")
        }
    }

    @ViewBuilder private var content: some View {
        switch model.chartPhase {
        case .idle, .loading:
            SkeletonBlock(height: AssetDetailMetrics.chartHeight, radius: MonacoTheme.Radius.card)
                .padding(.horizontal, MonacoTheme.Space.gutter)
                .accessibilityIdentifier("asset-detail-chart-loading")
        case .failed:
            MonacoErrorRow(thing: "price history", identifier: "asset-detail-chart-failed") {
                Task { await model.loadChart(range: model.selectedRange) }
            }
            .frame(minHeight: AssetDetailMetrics.chartHeight)
        case .loaded:
            if let chart = model.chart, chart.isDrawable {
                ribbon(chart)
            } else {
                QuietChart(message: "\(PreIpoCopy.chartEmpty) The curve draws as it trades.")
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                    .frame(minHeight: AssetDetailMetrics.chartHeight)
                    .accessibilityIdentifier("asset-detail-chart-empty")
            }
        }
    }

    private func ribbon(_ chart: AssetChartSeries) -> some View {
        let points = chart.plotted.indices.compactMap { index in
            chart.point(at: index).map { CurvePoint(at: $0.date, value: $0.priceUsdcMicros) }
        }
        return MonacoRibbonChart(points: points, direction: direction, inset: 0, selection: $scrubbedIndex)
            .frame(height: AssetDetailMetrics.chartHeight)
            .overlay { if scrubbedIndex == nil { AssetTraderFaces(points: points, traders: traders) } }
            .accessibilityElement(children: .ignore)
            .accessibilityLabel("\(chart.range.label) price history")
            .accessibilityValue(spokenValue(chart, points: points))
            .accessibilityAdjustableAction {
                scrubbedIndex = MonacoScrubStep.next(
                    from: scrubbedIndex, forward: $0 == .increment, count: points.count)
            }
            .accessibilityIdentifier("asset-detail-chart")
    }

    private func spokenValue(_ chart: AssetChartSeries, points: [CurvePoint]) -> String {
        if let scrub = AssetScrubHeader(chart: chart, index: scrubbedIndex) {
            return "\(scrub.price), \(scrub.caption)"
        }
        let change = model.rangeChange?.basisPoints.map {
            PnLSpeech.percent(PercentFormatter.format(basisPoints: $0, signed: true))
        }
        var faces: [String] = []
        if let first = points.first, let last = points.last {
            faces = AssetTrader.placed(traders, from: first.at, to: last.at).map { "\($0.trader.name) traded" }
        }
        return ([change].compactMap { $0 } + faces).joined(separator: ", ")
    }

    private var direction: PortfolioSummary.Direction {
        switch model.rangeChange?.basisPoints ?? 0 {
        case 0: .flat
        case 1...: .up
        default: .down
        }
    }
}

private struct AssetTraderFaces: View {
    let points: [CurvePoint]
    let traders: [AssetTrader]

    var body: some View {
        GeometryReader { proxy in
            if let first = points.first, let last = points.last {
                let heights = MonacoRibbonHeights.sampled(points)
                let placed = AssetTrader.placed(traders, from: first.at, to: last.at)
                ForEach(placed, id: \.trader.id) { trader, position in
                    MonacoAvatar(
                        photoURL: trader.photoURL, displayName: trader.name, size: AssetDetailMetrics.face,
                        seed: trader.userID
                    )
                    .position(center(at: position, of: heights, in: proxy.size))
                }
            }
        }
        .allowsHitTesting(false)
    }

    private func center(at position: Double, of heights: MonacoRibbonHeights, in size: CGSize) -> CGPoint {
        guard !heights.values.isEmpty else { return .zero }
        let index = Int((CGFloat(position) * CGFloat(heights.values.count - 1)).rounded())
        let point = MonacoRibbonMetrics.point(at: index, of: heights, in: size, inset: 0)
        let half = AssetDetailMetrics.face / 2
        return CGPoint(
            x: min(max(point.x, half + MonacoTheme.Space.xs), size.width - half - MonacoTheme.Space.xs),
            y: max(point.y - AssetDetailMetrics.faceLift, half))
    }
}
