import MonacoCore
import SwiftUI

struct MarketsWatchRow: View {
    let asset: MarketAsset
    var title: String?
    let subline: String
    var isLast = false
    let identifier: String
    let open: (MarketAsset) -> Void

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var name: String { title ?? AssetDisplayName.format(catalogName: asset.name, kind: asset.kind) }

    var body: some View {
        Button {
            open(asset)
        } label: {
            MarketsRowFrame(isLast: isLast) {
                StockMark(
                    symbol: asset.symbol, displayName: asset.name, assetKind: asset.kind,
                    size: MarketsRowMetrics.logo, logoURL: asset.logoURL)
            } labels: {
                Text(name)
                    .font(MonacoTheme.Typo.rowTitle)
                    .foregroundStyle(MonacoTheme.primaryText)
                    .fixedSize(horizontal: false, vertical: true)
                Text(subline)
                    .font(MonacoTheme.Typo.subhead)
                    .foregroundStyle(MonacoTheme.secondaryText)
                    .fixedSize(horizontal: false, vertical: true)
            } trailing: {
                if let series = asset.sparkline, !dynamicTypeSize.isAccessibilitySize {
                    Sparkline(
                        series: series, tone: asset.dayTone, width: MarketsRowMetrics.sparkline.width,
                        height: MarketsRowMetrics.sparkline.height)
                }
                figures
            }
        }
        .buttonStyle(.monacoRow)
        .accessibilityIdentifier(identifier)
    }

    private var figures: some View {
        VStack(alignment: dynamicTypeSize.isAccessibilitySize ? .leading : .trailing, spacing: MonacoTheme.Space.xs) {
            if let micros = asset.priceMicros {
                MoneyText(micros: micros, style: .row)
            } else {
                Text("—").font(MonacoTheme.Typo.headline).foregroundStyle(MonacoTheme.secondaryText)
            }
            if let basisPoints = asset.changeBasisPoints {
                MarketsDayChange(basisPoints: basisPoints).font(MonacoTheme.Typo.subhead.monospacedDigit())
            } else {
                Text("—").font(MonacoTheme.Typo.subhead).foregroundStyle(MonacoTheme.secondaryText)
            }
        }
    }
}

struct MarketsDayChange: View {
    let basisPoints: Int64

    var body: some View {
        let text = PercentFormatter.format(basisPoints: basisPoints, signed: true)
        Text(text)
            .foregroundStyle(MonacoTheme.signed(text))
            .lineLimit(1)
            .accessibilityLabel(PnLSpeech.percent(text))
    }
}
