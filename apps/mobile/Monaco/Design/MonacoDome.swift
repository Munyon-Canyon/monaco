import SwiftUI

struct MonacoDome<Content: View>: View {
    var size: CGFloat = 44
    var isGo = false
    var isStop = false
    @ViewBuilder let content: Content

    var body: some View {
        content
            .foregroundStyle(MonacoTheme.primaryText)
            .frame(width: size, height: size)
            .monacoMaterial(isStop ? .stop : isGo ? .go : .icon, in: Circle())
    }
}

struct MonacoResultBadge: ViewModifier {
    let isDone: Bool

    private static let size: CGFloat = 20
    private static let ring: CGFloat = 2
    private static let reach: CGFloat = 5

    func body(content: Content) -> some View {
        content.overlay(alignment: .bottomTrailing) {
            MonacoDome(size: Self.size, isGo: isDone) {
                Image(monaco: isDone ? .check : .close).font(.system(size: 10, weight: .semibold))
            }
            .padding(Self.ring)
            .background(MonacoTheme.canvas, in: Circle())
            .offset(x: Self.reach + Self.ring, y: Self.reach + Self.ring)
            .accessibilityHidden(true)
        }
    }
}

extension View {
    func monacoResultBadge(isDone: Bool) -> some View {
        modifier(MonacoResultBadge(isDone: isDone))
    }
}
