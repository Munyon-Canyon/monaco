import MonacoCore
import SwiftUI

struct AssetAbout: View {
    let detail: AssetDetailPresentation
    let day: AssetDayFacts?
    let showInfo: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
            section("Today", range: today, cells: detail.stats?.today(lastCloseMicros: day?.lastCloseMicros) ?? [])
            section("The past year", range: year, cells: [])
            section("Size", range: nil, cells: detail.stats?.size ?? [])
            Button("Where these numbers come from", action: showInfo)
                .buttonStyle(.monacoText)
                .accessibilityIdentifier("asset-stats-info-button")
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("asset-about")
    }

    private var today: AssetPriceRange? {
        AssetPriceRange(lowMicros: day?.lowMicros, highMicros: day?.highMicros, priceMicros: detail.priceMicros)
    }

    private var year: AssetPriceRange? {
        AssetPriceRange(
            lowMicros: detail.stats?.yearLowMicros, highMicros: detail.stats?.yearHighMicros,
            priceMicros: detail.priceMicros)
    }

    @ViewBuilder private func section(_ title: String, range: AssetPriceRange?, cells: [AssetStatCell]) -> some View {
        if range != nil || !cells.isEmpty {
            VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
                MonacoSectionHeader(title).padding(.bottom, -MonacoTheme.Space.m)
                if let range { AssetRangeBar(range: range) }
                if !cells.isEmpty { AssetFacts(cells: cells) }
            }
        }
    }
}

private struct AssetRangeBar: View {
    let range: AssetPriceRange

    private static let track: CGFloat = 6
    private static let knob: CGFloat = 14

    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
            Text("Price range").font(MonacoTheme.Typo.subhead).foregroundStyle(MonacoTheme.secondaryText)
            Capsule()
                .fill(MonacoTheme.hairline)
                .frame(height: Self.track)
                .overlay {
                    GeometryReader { proxy in
                        Circle()
                            .fill(MonacoTheme.primaryText)
                            .frame(width: Self.knob, height: Self.knob)
                            .position(
                                x: Self.knob / 2 + (proxy.size.width - Self.knob) * CGFloat(range.positionBasisPoints)
                                    / 10_000,
                                y: proxy.size.height / 2)
                    }
                }
                .padding(.vertical, (Self.knob - Self.track) / 2)
            HStack {
                Text(range.lowText)
                Spacer(minLength: MonacoTheme.Space.sm)
                Text(range.highText)
            }
            .font(MonacoTheme.Typo.headline.monospacedDigit())
            .foregroundStyle(MonacoTheme.primaryText)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Price range")
        .accessibilityValue("\(range.lowText) to \(range.highText)")
    }
}

private struct AssetFacts: View {
    let cells: [AssetStatCell]

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private static let columnGap: CGFloat = 20

    var body: some View {
        let column = GridItem(.flexible(), spacing: Self.columnGap, alignment: .topLeading)
        LazyVGrid(
            columns: Array(repeating: column, count: dynamicTypeSize.isAccessibilitySize ? 1 : 2),
            alignment: .leading, spacing: MonacoTheme.Space.m
        ) {
            ForEach(cells, id: \.label) { cell in
                VStack(alignment: .leading, spacing: 0) {
                    Text(cell.label).font(MonacoTheme.Typo.subhead).foregroundStyle(MonacoTheme.secondaryText)
                    Text(cell.value)
                        .font(MonacoTheme.Typo.headline.monospacedDigit())
                        .foregroundStyle(MonacoTheme.primaryText)
                }
                .accessibilityElement(children: .combine)
            }
        }
    }
}
