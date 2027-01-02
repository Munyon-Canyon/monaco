import MonacoCore
import SwiftUI

enum MarketsRowMetrics {
    static let logo: CGFloat = 44
    static let height = MonacoTheme.Size.row
    static let sparkline = CGSize(width: 62, height: 34)
    static let crest: CGFloat = 56
}

struct MarketsPreIpoRow: View {
    let asset: MarketAsset
    var isLast = false
    let identifier: String
    let open: (MarketAsset) -> Void

    private var name: String { AssetDisplayName.format(catalogName: asset.name, kind: asset.kind) }

    private var roundLine: String {
        PreIpoRowCopy.roundLine(
            valuationMicros: asset.valuationMicros, lastRoundOn: asset.lastRoundOn,
            estimateAsOf: asset.estimate?.asOf, ticker: asset.ticker, today: WallClock.now())
    }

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
                Text(roundLine)
                    .font(MonacoTheme.Typo.subhead)
                    .foregroundStyle(MonacoTheme.secondaryText)
                    .fixedSize(horizontal: false, vertical: true)
            } trailing: {
                VStack(alignment: .trailing, spacing: MonacoTheme.Space.xs) {
                    if let estimate = asset.estimate {
                        MoneyText(micros: estimate.priceMicros, style: .row)
                    } else {
                        Text("—").font(MonacoTheme.Typo.headline).foregroundStyle(MonacoTheme.secondaryText)
                    }
                    Text(PreIpoRowCopy.eligibility(tradable: asset.isTradable))
                        .font(MonacoTheme.Typo.subhead)
                        .foregroundStyle(MonacoTheme.secondaryText)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
        .buttonStyle(.monacoRow)
        .accessibilityIdentifier(identifier)
    }
}

struct MarketsRowFrame<Leading: View, Labels: View, Trailing: View>: View {
    var isLast = false
    var mark = MarketsRowMetrics.logo
    @ViewBuilder let leading: Leading
    @ViewBuilder let labels: Labels
    @ViewBuilder let trailing: Trailing

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        Group {
            if dynamicTypeSize.isAccessibilitySize {
                VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
                    HStack(spacing: MonacoTheme.Space.sm) {
                        leading
                        VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) { labels }
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    HStack(spacing: MonacoTheme.Space.sm) { trailing }
                        .fixedSize()
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
                .padding(.vertical, MonacoTheme.Space.s)
            } else {
                HStack(spacing: MonacoTheme.Space.sm) {
                    leading
                    VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) { labels }
                        .frame(maxWidth: .infinity, alignment: .leading)
                    trailing
                }
            }
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .frame(minHeight: MarketsRowMetrics.height)
        .contentShape(Rectangle())
        .overlay(alignment: .bottom) {
            if !isLast {
                MonacoRule().padding(
                    .leading, MonacoTheme.Space.gutter + mark + MonacoTheme.Space.sm)
            }
        }
    }
}
