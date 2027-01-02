import SwiftUI

struct MonacoTabBar<Tab: Hashable, Action: View>: View {
    struct Item {
        let tab: Tab
        let title: String
        let systemImage: String
        var badge = 0
    }

    let items: [Item]
    @Binding var selection: Tab
    @ViewBuilder let action: Action

    @Namespace private var lens
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        HStack(spacing: MonacoTheme.Space.s) {
            HStack(spacing: 0) {
                ForEach(items, id: \.tab) { item in button(item) }
            }
            .padding(MonacoTheme.Space.xs)
            .monacoMaterial(.glass, in: .monacoPill)
            action
        }
        .frame(height: MonacoTheme.Size.tabBar)
        .dynamicTypeSize(...DynamicTypeSize.xxLarge)
    }

    private func button(_ item: Item) -> some View {
        let isSelected = item.tab == selection
        return Button {
            guard !isSelected else { return }
            Haptics.selection()
            withAnimation(reduceMotion ? nil : .easeOut(duration: MonacoTheme.Motion.change)) { selection = item.tab }
        } label: {
            VStack(spacing: MonacoTheme.Space.xs) {
                Image(systemName: item.systemImage)
                    .font(.system(size: 20, weight: .medium))
                    .frame(height: 22)
                    .overlay(alignment: .topTrailing) {
                        if item.badge > 0 {
                            Circle().fill(MonacoTheme.unreadDot).frame(width: 8, height: 8).offset(x: 6)
                        }
                    }
                Text(item.title).font(MonacoTheme.Typo.tab).lineLimit(1)
            }
            .symbolVariant(.fill)
            .foregroundStyle(isSelected ? MonacoTheme.primaryText : MonacoTheme.controlText)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background {
                if isSelected { MonacoLens().matchedGeometryEffect(id: "lens", in: lens) }
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(item.title)
        .accessibilityValue(item.badge > 0 ? "\(item.badge) new" : "")
        .accessibilityAddTraits(isSelected ? [.isSelected] : [])
        .accessibilityShowsLargeContentViewer { Label(item.title, systemImage: item.systemImage) }
    }
}
