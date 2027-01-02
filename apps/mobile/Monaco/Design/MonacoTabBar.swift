import SwiftUI

struct MonacoTabBar<Tab: Hashable, Action: View>: View {
    struct Item {
        let tab: Tab
        let title: String
        let systemImage: String
        var identifier = ""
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
            .animation(reduceMotion ? nil : .easeOut(duration: MonacoTheme.Motion.change), value: selection)
            .accessibilityElement(children: .contain)
            .accessibilityAddTraits(.isTabBar)
            action
        }
        .frame(height: MonacoTheme.Size.tabBar)
        .dynamicTypeSize(...DynamicTypeSize.xxLarge)
    }

    private func button(_ item: Item) -> some View {
        let isSelected = item.tab == selection
        return Button {
            Haptics.selection()
            selection = item.tab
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
        .buttonStyle(.monacoSelect)
        .accessibilityLabel(item.title)
        .accessibilityIdentifier(item.identifier)
        .accessibilityValue(item.badge > 0 ? "\(item.badge) new" : "")
        .accessibilityAddTraits(isSelected ? [.isSelected] : [])
        .accessibilityShowsLargeContentViewer { Label(item.title, systemImage: item.systemImage) }
    }
}

struct MonacoTabBarHiddenKey: PreferenceKey {
    static let defaultValue = false

    static func reduce(value: inout Bool, nextValue: () -> Bool) {
        value = value || nextValue()
    }
}

extension View {
    func monacoTabBarHidden(_ isHidden: Bool = true) -> some View {
        preference(key: MonacoTabBarHiddenKey.self, value: isHidden)
    }
}
