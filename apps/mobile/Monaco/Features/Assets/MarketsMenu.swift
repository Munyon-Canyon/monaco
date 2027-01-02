import MonacoCore
import SwiftUI

struct MarketsMenu: View {
    let browse: MonacoCore.StocksTabModel.Browse
    let show: (MonacoCore.StocksTabModel.Browse) -> Void
    let openList: (MonacoCore.MarketsListModel.Order) -> Void

    var body: some View {
        Menu {
            Picker("Show", selection: Binding(get: { browse }, set: show)) {
                ForEach(MonacoCore.StocksTabModel.availableBrowses, id: \.self) { option in
                    Text(option.title).tag(option)
                }
            }
            Section("Sort every stock") {
                ForEach(MonacoCore.MarketsListModel.Order.allCases, id: \.self) { order in
                    Button(order.title) { openList(order) }
                }
            }
        } label: {
            Image(monaco: .filter)
                .monacoToolbarIcon()
                .frame(width: 44, height: 44)
                .monacoToolbarCircle()
                .contentShape(Circle())
        }
        .accessibilityLabel("Filter and sort")
        .accessibilityValue(browse.title)
        .accessibilityIdentifier("markets-menu")
    }
}
