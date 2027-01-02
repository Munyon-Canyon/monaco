import MonacoCore
import SwiftUI

struct CurveScrubChart: View {
    let curve: ValueCurve
    let plot: ValueCurve.Plot
    let range: LeaderboardRange
    var height: CGFloat = MonacoTheme.Size.chart
    var showsDateRange = false
    @Binding var selection: Int?
    let identifier: String

    static func tooltipAmount(_ change: ValueCurve.Change?) -> String? {
        change?.amountText ?? change?.percentText
    }

    var body: some View {
        let points = curve.plotted(plot)
        VStack(spacing: 0) {
            MonacoRibbonChart(
                points: points, direction: curve.change(plot)?.direction ?? .flat,
                label: { Self.tooltipAmount(curve.change(plot, to: $0)) }, selection: $selection
            )
            .frame(height: height)
            if showsDateRange, let dates { MonacoChartDateRow(first: dates.first, last: dates.last) }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(range.accessibilityName) performance history")
        .accessibilityValue(spokenValue(points.count))
        .accessibilityAdjustableAction {
            selection = MonacoScrubStep.next(from: selection, forward: $0 == .increment, count: points.count)
        }
        .accessibilityIdentifier(identifier)
    }

    private var dates: (first: String, last: String)? {
        let bars = curve.chartBars
        let window = ChartWindow.initial(bars: bars, intervalSeconds: curve.slotSeconds, visibleBars: bars.count)
        return MonacoChartDateRow.labels(bars: bars, window: window, intervalSeconds: curve.slotSeconds)
    }

    private func spokenValue(_ count: Int) -> String {
        guard count > 0 else { return "No price history" }
        let change = curve.change(plot, to: min(selection ?? count - 1, count - 1))
        return [change?.amountText, change?.percentText].compactMap { $0 }.joined(separator: " ")
    }
}

struct CurveScrubChartFrame<Content: View>: View {
    var height: CGFloat = MonacoTheme.Size.chart
    var showsDateRange = false
    @ViewBuilder var content: Content

    var body: some View {
        VStack(spacing: 0) {
            content.frame(height: height)
            if showsDateRange {
                MonacoChartDateRow(first: " ", last: " ").hidden()
            }
        }
    }
}

struct CurveChangeLine: View {
    let curve: ValueCurve?
    let plot: ValueCurve.Plot
    var range: LeaderboardRange = .oneDay
    var selection: Int?

    var body: some View {
        Text(text)
            .font(MonacoTheme.Typo.dataCaption)
            .foregroundStyle(color)
            .lineLimit(1)
            .minimumScaleFactor(0.8)
            .accessibilityIdentifier("curve-change-line")
    }

    private var change: ValueCurve.Change? {
        guard let curve else { return nil }
        guard let selection else { return curve.change(plot) }
        return curve.change(plot, to: min(selection, max(curve.plotted(plot).count - 1, 0)))
    }

    private var color: Color {
        switch change?.direction ?? .flat {
        case .up: MonacoTheme.profitVivid
        case .down: MonacoTheme.lossVivid
        case .flat: MonacoTheme.muted
        }
    }

    private var text: String {
        let date = selection.flatMap { selected -> Date? in
            guard let points = curve?.plotted(plot), !points.isEmpty else { return nil }
            return points[min(selected, points.count - 1)].at
        }
        return Self.text(change: change, range: range, at: date)
    }

    static func text(
        change: ValueCurve.Change?,
        range: LeaderboardRange,
        at date: Date? = nil,
        locale: Locale = .autoupdatingCurrent,
        timeZone: TimeZone = .autoupdatingCurrent
    ) -> String {
        guard let change else { return " " }
        var parts = [change.amountText, change.percentText.map { change.amountText == nil ? $0 : "(\($0))" }]
            .compactMap { $0 }
        if parts.isEmpty { return " " }
        if let date {
            let stamp = ChartScrubLabel.caption(
                for: date, range: range.scrubLabelRange, locale: locale, timeZone: timeZone)
            parts.append("· \(stamp)")
        } else {
            parts.append(range.accessibilityName)
        }
        return parts.joined(separator: " ")
    }
}
