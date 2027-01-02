import SwiftUI

struct MonacoCanvasBackground: View {
    let hasOrbs: Bool
    let openedAt: Date?
    @MonacoReduceTransparency private var reduceTransparency

    var body: some View {
        ZStack {
            MonacoTheme.canvas
            if hasOrbs && !reduceTransparency { MonacoOrbs(openedAt: openedAt) }
        }
        .ignoresSafeArea()
    }
}

struct MonacoCanvasModifier: ViewModifier {
    let isOn: Bool
    @Environment(\.canvasOpenedAt) private var outerOpenedAt
    @Environment(\.canvasHasOrbs) private var hasOrbs
    @State private var ownOpenedAt: Date?

    private var openedAt: Date? { outerOpenedAt ?? ownOpenedAt }

    func body(content: Content) -> some View {
        content
            .environment(\.canvasOpenedAt, openedAt)
            .backgroundPreferenceValue(MonacoCanvasKey.self) { isCovered in
                if isOn { MonacoCanvasBackground(hasOrbs: hasOrbs && !isCovered, openedAt: openedAt) }
            }
            .transformPreference(MonacoCanvasKey.self) { $0 = $0 || isOn }
            .onAppear { ownOpenedAt = ownOpenedAt ?? .now }
    }
}

extension EnvironmentValues {
    @Entry var canvasOpenedAt: Date?
    @Entry var canvasHasOrbs = true
}

struct MonacoCanvasKey: PreferenceKey {
    static let defaultValue = false
    static func reduce(value: inout Bool, nextValue: () -> Bool) { value = value || nextValue() }
}

/// Canvas + ink for a tab root or pushed screen.
struct MonacoScreen<Content: View>: View {
    @ViewBuilder var content: Content

    var body: some View {
        content
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .monacoCanvas()
            .foregroundStyle(MonacoTheme.ink)
    }
}

enum MonacoSearchFieldMetrics {
    static let minHeight: CGFloat = 50
    static let iconSize: CGFloat = 18
    static let clear: CGFloat = 34
}

struct MonacoSearchField: View {
    var placeholder: String
    @Binding var text: String
    var isEnabled: Bool = true
    var showsClear: Bool = true
    var fieldIdentifier: String = "monaco-search-field"
    var clearIdentifier: String = "monaco-search-clear"
    var autofocus: Bool = false

    @FocusState private var isFocused: Bool

    @ScaledMetric(relativeTo: .body) private var iconSize = MonacoSearchFieldMetrics.iconSize

    var body: some View {
        HStack(spacing: MonacoTheme.Space.s) {
            Image(systemName: "magnifyingglass")
                .font(.system(size: iconSize))
                .foregroundStyle(MonacoTheme.secondaryText)
                .accessibilityHidden(true)
            TextField("", text: $text, prompt: Text(placeholder).foregroundStyle(MonacoTheme.secondaryText))
                .font(MonacoTheme.Typo.body)
                .foregroundStyle(MonacoTheme.ink)
                .tint(MonacoTheme.accent)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .submitLabel(.search)
                .focused($isFocused)
                .disabled(!isEnabled)
                .accessibilityLabel(placeholder)
                .accessibilityIdentifier(fieldIdentifier)
            if !text.isEmpty, isEnabled, showsClear {
                Button {
                    text = ""
                } label: {
                    MonacoDome(size: MonacoSearchFieldMetrics.clear) {
                        Image(monaco: .close).font(MonacoTheme.Typo.caption.bold())
                    }
                    .frame(width: 44, height: 44)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.monacoPlain)
                .accessibilityLabel("Clear search")
                .accessibilityIdentifier(clearIdentifier)
            }
        }
        .padding(.leading, MonacoTheme.Space.sm)
        .padding(.trailing, text.isEmpty || !showsClear ? MonacoTheme.Space.sm : 0)
        .frame(minHeight: MonacoSearchFieldMetrics.minHeight)
        .monacoCarved(in: .monacoPill)
        .opacity(isEnabled ? 1 : 0.6)
        .onAppear { if autofocus { isFocused = true } }
    }
}

extension View {
    func monacoSwitch() -> some View {
        toggleStyle(.switch).tint(MonacoTheme.brandFill)
    }
}

enum MonacoSelectionTickMetrics {
    static let size: CGFloat = 22
    static let glyphSize: CGFloat = 12
    static let borderWidth: CGFloat = 1
}

struct MonacoSelectionTick: View {
    let isSelected: Bool

    var body: some View {
        Circle()
            .fill(isSelected ? MonacoTheme.brandFill : Color.clear)
            .overlay {
                Circle().strokeBorder(
                    isSelected ? MonacoTheme.brandFill : MonacoTheme.border,
                    lineWidth: MonacoSelectionTickMetrics.borderWidth)
            }
            .overlay {
                if isSelected {
                    Image(systemName: "checkmark")
                        .font(.system(size: MonacoSelectionTickMetrics.glyphSize, weight: .bold))
                        .foregroundStyle(MonacoTheme.onBrand)
                }
            }
            .frame(width: MonacoSelectionTickMetrics.size, height: MonacoSelectionTickMetrics.size)
            .accessibilityElement(children: .ignore)
            .accessibilityValue(isSelected ? "Selected" : "Not selected")
    }
}
