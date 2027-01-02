import MonacoAPI
import MonacoCore
import SwiftUI

struct MonacoPerformanceChart: View {
    let model: ValueChartModel?
    let plot: ValueCurve.Plot
    let thing: String
    let identifier: String
    let statePrefix: String
    let rangePrefix: String
    var height: CGFloat = MonacoTheme.Size.chart

    @State private var selection: Int?

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            switch model?.state ?? .loading {
            case .idle, .loading:
                MonacoPerformanceChartSkeleton(
                    identifier: "\(statePrefix)-loading", ranges: model?.ranges ?? LeaderboardRange.figurePeriods,
                    height: height)
            case .failed:
                MonacoErrorRow(thing: thing, identifier: "\(statePrefix)-failed") {
                    Task { await model?.load() }
                }
            case .loaded:
                if let model { loaded(model) }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    @ViewBuilder private func loaded(_ model: ValueChartModel) -> some View {
        let shown = model.shownRange ?? model.range
        if let curve = model.curve, curve.hasEnoughHistory {
            CurveScrubChart(
                curve: curve, plot: plot, range: shown, height: height, selection: $selection, identifier: identifier)
        } else {
            CurveScrubChartFrame(height: height) {
                Text(shown.shortHistoryLine)
                    .font(MonacoTheme.Typo.caption)
                    .foregroundStyle(MonacoTheme.muted)
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
                    .accessibilityIdentifier("\(statePrefix)-short")
            }
        }
        MonacoRangeChips(ranges: model.ranges, selection: model.range, identifierPrefix: rangePrefix) { range in
            selection = nil
            Task { await model.select(range) }
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
    }
}

struct MonacoPerformanceChartSkeleton: View {
    let identifier: String
    var ranges = LeaderboardRange.figurePeriods
    var height: CGFloat = MonacoTheme.Size.chart

    var body: some View {
        VStack(spacing: 0) {
            CurveScrubChartFrame(height: height) {
                SkeletonBlock(height: nil, radius: MonacoTheme.Radius.cardTight)
                    .padding(.horizontal, MonacoTheme.Space.gutter)
            }
            MonacoRangeChipsSkeleton(ranges: ranges)
                .padding(.horizontal, MonacoTheme.Space.gutter)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Loading the chart")
        .accessibilityIdentifier(identifier)
    }
}
