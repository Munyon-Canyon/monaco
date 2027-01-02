import MonacoCore
import SwiftUI

struct PeekAction: Identifiable {
    let id: String
    let title: String
    let icon: MonacoIcon
    var isOn = false
    var isDestructive = false
    let perform: () -> Void
}

struct PeekOverlay<Lifted: View>: View {
    let target: ReactionTarget
    let frame: CGRect
    let identifier: String
    let actions: [PeekAction]
    let onReact: (String) -> Void
    let onOpenPicker: () -> Void
    let onDismiss: () -> Void
    @ViewBuilder let lifted: Lifted

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var stackHeight: CGFloat = 0

    private static var menuWidth: CGFloat { 250 }
    private static var iconWidth: CGFloat { 26 }
    private static var iconGap: CGFloat { 14 }
    private static var rowHeight: CGFloat { 50 }
    private static var dim: Double { 0.84 }

    var body: some View {
        GeometryReader { proxy in
            ZStack(alignment: .topLeading) {
                MonacoTheme.canvas.opacity(Self.dim)
                    .contentShape(Rectangle())
                    .onTapGesture(perform: onDismiss)
                    .accessibilityHidden(true)
                if dynamicTypeSize.isAccessibilitySize || stackHeight > room(in: proxy) {
                    ScrollView {
                        stack
                            .padding(MonacoTheme.Space.gutter)
                            .background { Color.clear.contentShape(Rectangle()).onTapGesture(perform: onDismiss) }
                    }
                    .safeAreaPadding(proxy.safeAreaInsets)
                } else {
                    stack
                        .frame(width: proxy.size.width - 2 * MonacoTheme.Space.gutter)
                        .onGeometryChange(for: CGFloat.self) {
                            $0.size.height
                        } action: {
                            stackHeight = $0
                        }
                        .offset(x: MonacoTheme.Space.gutter, y: top(in: proxy))
                }
            }
        }
        .ignoresSafeArea()
        .accessibilityElement(children: .contain)
        .accessibilityAddTraits(.isModal)
        .accessibilityAction(.escape, onDismiss)
        .accessibilityIdentifier(identifier)
    }

    private func room(in proxy: GeometryProxy) -> CGFloat {
        proxy.size.height - proxy.safeAreaInsets.top - proxy.safeAreaInsets.bottom - 2 * MonacoTheme.Space.m
    }

    private func top(in proxy: GeometryProxy) -> CGFloat {
        let insets = proxy.safeAreaInsets
        let tray = MonacoTheme.ReactionChipMetrics.tapSize + MonacoTheme.Space.s
        let lowest = proxy.size.height - insets.bottom - stackHeight - MonacoTheme.Space.m
        return max(insets.top + MonacoTheme.Space.s, min(frame.minY - tray, lowest))
    }

    private var stack: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.sm) {
            QuickReactionTray(
                target: target, closesItself: false, onOpenPicker: onOpenPicker, onPick: onReact, onClose: onDismiss)
            lifted
                .allowsHitTesting(false)
                .accessibilityHidden(true)
                .monacoMaterial(
                    .raised, in: RoundedRectangle(cornerRadius: MonacoTheme.Radius.card, style: .continuous))
            menu
        }
    }

    private var menu: some View {
        VStack(spacing: 0) {
            ForEach(actions) { action in
                Button {
                    onDismiss()
                    action.perform()
                } label: {
                    HStack(spacing: Self.iconGap) {
                        Image(monaco: action.icon, filled: action.isOn).frame(width: Self.iconWidth)
                        Text(action.title)
                            .monacoPrivate()
                            .multilineTextAlignment(.leading)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    .font(MonacoTheme.Typo.headline)
                    .foregroundStyle(action.isDestructive ? MonacoTheme.destructive : MonacoTheme.primaryText)
                    .padding(.horizontal, PostActionLabel.inset)
                    .padding(.vertical, MonacoTheme.Space.xs)
                    .frame(minHeight: Self.rowHeight)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.monacoPlain)
                .accessibilityIdentifier(action.id)
            }
        }
        .padding(MonacoTheme.Space.s)
        .frame(width: dynamicTypeSize.isAccessibilitySize ? nil : Self.menuWidth)
        .background(
            RoundedRectangle(cornerRadius: MonacoTheme.Radius.card, style: .continuous)
                .fill(MonacoTheme.surfaceSunken))
    }
}

private final class PeekFrame {
    var frame: CGRect = .zero
}

private struct PeekOnHold: ViewModifier {
    let isEnabled: Bool
    let onPeek: (CGRect) -> Void

    @State private var box = PeekFrame()

    func body(content: Content) -> some View {
        content
            .onGeometryChange(for: CGRect.self) {
                $0.frame(in: .global)
            } action: {
                box.frame = $0
            }
            .highPriorityGesture(
                LongPressGesture().onEnded { _ in
                    Haptics.tap()
                    onPeek(box.frame)
                }, including: isEnabled ? .all : .subviews)
    }
}

extension View {
    func peekOnHold(isEnabled: Bool = true, _ onPeek: @escaping (CGRect) -> Void) -> some View {
        modifier(PeekOnHold(isEnabled: isEnabled, onPeek: onPeek))
    }

    func withoutAnimation(_ change: () -> Void) {
        var transaction = Transaction()
        transaction.disablesAnimations = true
        withTransaction(transaction, change)
    }
}
