import SwiftUI

struct MonacoWordmark: View {
    enum Style {
        case toolbar, welcome
    }

    private static let toolbarSize: CGFloat = 28
    private static let toolbarMaxSize: CGFloat = 34
    private static let welcomeWidth: CGFloat = 300

    let style: Style
    var isTitle = false

    @ScaledMetric(relativeTo: .title) private var scaledSize = Self.toolbarSize

    init(_ style: Style, isTitle: Bool = false) {
        self.style = style
        self.isTitle = isTitle
    }

    var body: some View {
        mark
            .foregroundStyle(MonacoTheme.primaryText)
            .accessibilityLabel("Monaco")
            .accessibilityAddTraits(isTitle ? .isHeader : [])
    }

    @ViewBuilder private var mark: some View {
        switch style {
        case .toolbar:
            Text("monaco")
                .font(.system(size: min(scaledSize, Self.toolbarMaxSize), weight: .bold))
                .lineLimit(1)
        case .welcome:
            Image("Wordmark")
                .resizable()
                .scaledToFit()
                .frame(width: Self.welcomeWidth)
        }
    }
}
