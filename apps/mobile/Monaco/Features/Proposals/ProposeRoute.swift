import SwiftUI

nonisolated enum ProposeStart: Hashable, Sendable {
    case buy, sell
}

nonisolated struct ProposeRoute: AppRoute {
    let cabalID: String
    var start: ProposeStart?

    @MainActor func destination() -> some View {
        ProposePickStockView(cabalID: cabalID, start: start ?? .buy)
    }
}
