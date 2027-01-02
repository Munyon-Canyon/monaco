import SwiftUI

struct MonacoAskTitle: View {
    let text: String

    private static let lineHeight: CGFloat = 44
    private static let tracking: CGFloat = -1.4
    @ScaledMetric(relativeTo: .largeTitle) private var scale: CGFloat = 1

    init(_ text: String) {
        self.text = text
    }

    var body: some View {
        styled
            .foregroundStyle(MonacoTheme.ink)
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, MonacoTheme.Space.xs)
            .accessibilityLabel(text.replacingOccurrences(of: "\n", with: " "))
            .accessibilityAddTraits(.isHeader)
    }

    @ViewBuilder private var styled: some View {
        let title = Text(text).font(MonacoTheme.Typo.ask).tracking(Self.tracking)
        if #available(iOS 26, *) {
            title.lineHeight(.exact(points: Self.lineHeight * scale))
        } else {
            title
        }
    }
}

struct MonacoAskPage<Content: View, Dock: View>: View {
    private let title: String?
    private let isOnCanvas: Bool
    private let content: Content
    private let dock: Dock

    init(
        title: String? = nil, isOnCanvas: Bool = true, @ViewBuilder content: () -> Content,
        @ViewBuilder dock: () -> Dock
    ) {
        self.title = title
        self.isOnCanvas = isOnCanvas
        self.content = content()
        self.dock = dock()
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: MonacoTheme.Space.sm) {
                if let title {
                    MonacoAskTitle(title).padding(.bottom, MonacoTheme.Space.sm)
                }
                content
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .padding(.top, MonacoTheme.Space.xs)
            .padding(.bottom, MonacoTheme.Space.m)
        }
        .scrollBounceBehavior(.basedOnSize)
        .scrollDismissesKeyboard(.interactively)
        .safeAreaInset(edge: .bottom, spacing: 0) {
            VStack(spacing: MonacoTheme.Space.titleGap) { dock }
                .frame(maxWidth: .infinity)
                .padding(.horizontal, MonacoTheme.Space.gutter)
                .padding(.top, MonacoTheme.Space.l)
                .padding(.bottom, MonacoTheme.Space.m)
                .background { if isOnCanvas { MonacoDockFade(height: MonacoTheme.Space.l) } }
        }
        .monacoCanvas(isOn: isOnCanvas)
        .navigationTitle("")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if title != nil {
                ToolbarItem(placement: .principal) { Color.clear.accessibilityHidden(true) }
            }
        }
    }
}

struct MonacoAskNote: View {
    let text: String

    init(_ text: String) {
        self.text = text
    }

    var body: some View {
        Text(text)
            .font(MonacoTheme.Typo.callout)
            .foregroundStyle(MonacoTheme.secondaryText)
            .fixedSize(horizontal: false, vertical: true)
            .padding(.horizontal, MonacoTheme.Space.xs)
    }
}

struct MonacoQuietAction: View {
    let title: String
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(title)
                .font(MonacoTheme.Typo.button)
                .frame(maxWidth: .infinity)
        }
        .buttonStyle(.monacoText)
    }
}
