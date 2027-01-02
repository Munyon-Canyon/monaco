import SwiftUI

nonisolated struct DiscoverCabalsRoute: AppRoute {
    var query = ""
    var focusesSearch = false

    @MainActor func destination() -> some View {
        DiscoverCabalsView(query: query, focusesSearch: focusesSearch)
    }
}
