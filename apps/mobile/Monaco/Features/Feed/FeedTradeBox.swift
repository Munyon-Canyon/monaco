import MonacoCore
import SwiftUI

struct FeedTradeBox: View {
    let trade: FeedPostFacts.Trade
    var showsChart = false
    var isBare = false

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private static let markSize: CGFloat = 40
    private static let chartHeight: CGFloat = 70
    private static let fill = 0.04

    var body: some View {
        if isBare {
            row
        } else {
            let shape = RoundedRectangle(cornerRadius: MonacoTheme.Radius.box, style: .continuous)
            VStack(spacing: MonacoTheme.Space.xs) {
                row
                if showsChart, !trade.chart.isEmpty { chart }
            }
            .padding(MonacoTheme.Space.sm)
            .background(MonacoTheme.primaryText.opacity(Self.fill), in: shape)
            .overlay { shape.strokeBorder(MonacoTheme.border, lineWidth: 1) }
            .contentShape(shape)
        }
    }

    private var row: some View {
        let isLarge = dynamicTypeSize.isAccessibilitySize
        let layout =
            isLarge
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: MonacoTheme.Space.s))
            : AnyLayout(HStackLayout(spacing: MonacoTheme.Space.sm))
        return layout {
            StockMark(
                symbol: trade.symbol, displayName: trade.assetName,
                assetKind: trade.isPreIPO ? .preIpo : .stock, size: Self.markSize,
                logoURL: CabalMark.resolvedURL(trade.logoURL))
            VStack(alignment: .leading, spacing: 0) {
                Text(trade.title)
                    .font(MonacoTheme.Typo.headline)
                    .foregroundStyle(MonacoTheme.primaryText)
                Text(trade.note)
                    .font(MonacoTheme.Typo.subhead)
                    .foregroundStyle(trade.isWarning ? MonacoTheme.warning : MonacoTheme.secondaryText)
            }
            .multilineTextAlignment(.leading)
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, alignment: .leading)
            .monacoPrivate()
            VStack(alignment: isLarge ? .leading : .trailing, spacing: 0) {
                if let amount = trade.amount {
                    Text(amount)
                        .moneyFigure(.row)
                        .foregroundStyle(MonacoTheme.primaryText)
                }
                if let bps = trade.returnBps {
                    let text = PercentFormatter.format(basisPoints: bps, signed: true, fractionDigits: 1)
                    Text(text)
                        .font(MonacoTheme.Typo.subhead)
                        .foregroundStyle(MonacoTheme.signed(text))
                }
            }
            .lineLimit(1)
            .fixedSize()
        }
    }

    private var chart: some View {
        MonacoRibbonChart(
            points: trade.chart, direction: (trade.returnBps ?? 0) < 0 ? .down : .up, inset: 0,
            selection: .constant(nil)
        )
        .frame(height: Self.chartHeight)
        .allowsHitTesting(false)
        .accessibilityHidden(true)
    }
}
