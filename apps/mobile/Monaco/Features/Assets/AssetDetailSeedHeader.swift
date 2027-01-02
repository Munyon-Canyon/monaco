import MonacoCore
import SwiftUI

struct AssetDetailSeedHeader: View {
    let symbol: String
    let seed: AssetSeed

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: MonacoTheme.Space.sm) {
                StockMark(symbol: symbol, displayName: seed.name, assetKind: seed.kind, size: 48, logoURL: seed.logoURL)
                VStack(alignment: .leading, spacing: 0) {
                    Text(seed.name)
                        .font(MonacoTheme.Typo.title)
                        .foregroundStyle(MonacoTheme.primaryText)
                    Text(seed.ticker)
                        .font(MonacoTheme.Typo.subhead)
                        .foregroundStyle(MonacoTheme.secondaryText)
                }
                Spacer(minLength: 0)
            }
            .padding(.bottom, MonacoTheme.Space.sm)
            if let micros = seed.priceMicros {
                Text(UsdAmountFormatter.format(micros: micros))
                    .moneyFont(.home)
                    .lineLimit(1)
                    .minimumScaleFactor(MoneyStyle.home.minimumScaleFactor)
            }
            if let basisPoints = seed.changeBasisPoints {
                MarketsDayChange(basisPoints: basisPoints).font(MonacoTheme.Typo.subhead.monospacedDigit())
            }
        }
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("asset-detail-seed-header")
    }
}
