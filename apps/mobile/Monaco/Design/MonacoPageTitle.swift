import SwiftUI

enum MonacoPageTitleMetrics {
    static let foldOffset: CGFloat = 36
}

struct MonacoPageTitle: View {
    let text: String

    var body: some View {
        Text(text)
            .font(MonacoTheme.Typo.title)
            .foregroundStyle(MonacoTheme.primaryText)
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityAddTraits(.isHeader)
    }
}

private struct MonacoFoldedTitle: ViewModifier {
    let title: String

    @State private var isFolded = false
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    func body(content: Content) -> some View {
        content
            .onScrollGeometryChange(for: Bool.self) { geometry in
                geometry.contentOffset.y + geometry.contentInsets.top > MonacoPageTitleMetrics.foldOffset
            } action: { _, folded in
                withAnimation(reduceMotion ? nil : .easeOut(duration: MonacoTheme.Motion.press)) { isFolded = folded }
            }
            .toolbar {
                ToolbarItem(placement: .principal) {
                    Text(title)
                        .font(MonacoTheme.Typo.section)
                        .foregroundStyle(MonacoTheme.primaryText)
                        .opacity(isFolded ? 1 : 0)
                        .accessibilityHidden(!isFolded)
                }
            }
    }
}

extension View {
    func monacoFoldedTitle(_ title: String) -> some View {
        modifier(MonacoFoldedTitle(title: title))
    }
}
