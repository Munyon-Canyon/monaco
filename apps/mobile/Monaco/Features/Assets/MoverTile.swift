import MonacoCore
import SwiftUI

extension MarketAsset {
    var dayTone: PnLTone {
        guard let basisPoints = changeBasisPoints, basisPoints != 0 else { return .flat }
        return basisPoints > 0 ? .profit : .loss
    }
}

struct MarketsTileRail: View {
    let title: String
    let identifier: String
    let assets: [MarketAsset]
    let open: (MarketAsset) -> Void

    private static let gap: CGFloat = 10

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            MonacoSectionHeader(title).padding(.horizontal, MonacoTheme.Space.gutter)
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: Self.gap) {
                    ForEach(assets) { asset in
                        MoverTile(asset: asset, identifier: "\(identifier)-\(asset.symbol)") { open(asset) }
                    }
                }
                .scrollTargetLayout()
            }
            .contentMargins(.horizontal, MonacoTheme.Space.gutter, for: .scrollContent)
            .scrollTargetBehavior(.viewAligned)
            .scrollClipDisabled()
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("\(identifier)-rail")
    }
}

struct MoverTile: View {
    let asset: MarketAsset
    let identifier: String
    let action: () -> Void

    @ScaledMetric(relativeTo: .body) private var width: CGFloat = MoverTile.width

    static let width: CGFloat = 128
    static let logo: CGFloat = 40
    static let padding: CGFloat = 14
    static let logoGap: CGFloat = 7
    static let lineGap: CGFloat = 3

    private var name: String { AssetDisplayName.format(catalogName: asset.name, kind: asset.kind) }

    private var price: String { asset.priceMicros.map { UsdAmountFormatter.format(micros: $0) } ?? "—" }

    private var spokenLabel: String {
        let move = asset.changeBasisPoints.map {
            PnLSpeech.percent(PercentFormatter.format(basisPoints: $0, signed: true))
        }
        return "\(name), \(price), today \(move ?? "unavailable")"
    }

    var body: some View {
        Button(action: action) { tile }
            .buttonStyle(MoverTileStyle())
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(spokenLabel)
            .accessibilityAddTraits(.isButton)
            .accessibilityIdentifier(identifier)
    }

    private var tile: some View {
        VStack(alignment: .leading, spacing: Self.lineGap) {
            StockMark(
                symbol: asset.symbol, displayName: asset.name, assetKind: asset.kind, size: Self.logo,
                logoURL: asset.logoURL
            )
            .padding(.bottom, Self.logoGap)
            Text(name).font(MonacoTheme.Typo.headline).minimumScaleFactor(1)
            Text(price).font(MonacoTheme.Typo.subhead.monospacedDigit())
            if let basisPoints = asset.changeBasisPoints {
                MarketsDayChange(basisPoints: basisPoints).font(MonacoTheme.Typo.headline.monospacedDigit())
            } else {
                Text("—").font(MonacoTheme.Typo.headline).foregroundStyle(MonacoTheme.secondaryText)
            }
        }
        .foregroundStyle(MonacoTheme.primaryText)
        .lineLimit(1)
        .minimumScaleFactor(0.7)
        .padding(Self.padding)
        .frame(width: width, alignment: .leading)
    }
}

private struct MoverTileStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        let shape = RoundedRectangle(cornerRadius: MonacoTheme.Radius.card, style: .continuous)
        configuration.label
            .monacoMaterial(.solid, in: shape)
            .opacity(configuration.isPressed ? 0.8 : 1)
            .contentShape(shape)
            .monacoPressFeedback(configuration.isPressed)
    }
}
