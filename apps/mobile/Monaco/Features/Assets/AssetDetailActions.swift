import MonacoCore
import SwiftUI

struct AssetDetailActions: View {
    let detail: AssetDetailPresentation
    let canSell: Bool
    var showsBuy = true
    let propose: (ProposeKind) -> Void

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        let layout =
            AssetDetailBuyCTA.layout(canSell: canSell, dynamicTypeSize: dynamicTypeSize) == .stacked
            ? AnyLayout(VStackLayout(spacing: MonacoTheme.Space.s))
            : AnyLayout(HStackLayout(spacing: MonacoTheme.Space.s))
        layout {
            if showsBuy {
                Button(AssetDetailBuyCTA.title(tradable: detail.isTradable)) { propose(.buy) }
                    .buttonStyle(.monacoPrimary)
                    .disabled(!AssetDetailBuyCTA.canBuy(tradable: detail.isTradable, quotable: detail.isQuotable))
                    .accessibilityIdentifier("asset-detail-propose-buy")
            }
            if canSell {
                Button(AssetDetailBuyCTA.sellTitle) { propose(.sell) }
                    .buttonStyle(.monacoSecondary)
                    .accessibilityIdentifier("asset-detail-propose-sell")
            }
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
    }
}

enum AssetDetailBuyCTA {
    static let sellTitle = "Sell"

    static func title(tradable: Bool) -> String {
        tradable ? "Buy" : "Unavailable"
    }

    static func canBuy(tradable: Bool, quotable: Bool) -> Bool { tradable && quotable }

    enum Layout: Equatable {
        case pair
        case stacked
        case buyOnly
    }

    static func layout(canSell: Bool, dynamicTypeSize: DynamicTypeSize) -> Layout {
        guard canSell else { return .buyOnly }
        return dynamicTypeSize >= .xxxLarge ? .stacked : .pair
    }

    static func open(
        symbol: String, kind: ProposeKind, tab: MainTab, catalogName: String? = nil, assetKind: AssetKind = .stock,
        navigator: (ProposeFromAssetRoute, MainTab) -> Void
    ) {
        navigator(
            ProposeFromAssetRoute(symbol: symbol, kind: kind, catalogName: catalogName, assetKind: assetKind), tab)
    }
}
