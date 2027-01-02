import SwiftUI

struct MonacoGlassButton: View {
    enum Style {
        case glass, quiet, selected
        case onCover
        case go
    }

    enum Placement {
        case toolbar, content
    }

    enum Size {
        case regular, compact, large
    }

    let systemImage: String
    let accessibilityLabel: String
    var style: Style
    var placement: Placement
    var size: Size
    var isBusy: Bool
    let action: () -> Void
    @MonacoReduceTransparency private var reduceTransparency

    @ScaledMetric(relativeTo: .body) private var regularDiameter: CGFloat = 44
    @ScaledMetric(relativeTo: .body) private var compactDiameter: CGFloat = 32
    @ScaledMetric(relativeTo: .body) private var glyphSize: CGFloat = 17

    init(
        systemImage: String,
        accessibilityLabel: String,
        style: Style = .glass,
        placement: Placement = .content,
        size: Size = .regular,
        isBusy: Bool = false,
        action: @escaping () -> Void
    ) {
        self.systemImage = systemImage
        self.accessibilityLabel = accessibilityLabel
        self.style = style
        self.placement = placement
        self.size = size
        self.isBusy = isBusy
        self.action = action
    }

    var body: some View {
        Button(action: action) {
            mark
                .frame(width: diameter, height: diameter)
                .modifier(MonacoGlassFill(material: style == .go ? .go : .glass, drawsCircle: drawsCircle))
                .frame(minWidth: hitSide, minHeight: hitSide)
                .contentShape(Rectangle())
        }
        .buttonStyle(MonacoGlassPressStyle())
        .frame(minWidth: 44, minHeight: 44)
        .contentShape(Rectangle())
        .disabled(isBusy)
        .accessibilityLabel(accessibilityLabel)
    }

    @ViewBuilder private var mark: some View {
        if isBusy {
            ProgressView().tint(glyphColor)
        } else {
            Image(systemName: systemImage)
                .font(.system(size: min(glyphSize, 26), weight: .medium))
                .symbolVariant(style == .selected ? .fill : .none)
                .symbolRenderingMode(.monochrome)
                .foregroundStyle(glyphColor)
        }
    }

    private var diameter: CGFloat {
        switch size {
        case .compact: min(compactDiameter, 56)
        case .regular: min(regularDiameter, 56)
        case .large: MonacoTheme.Size.tabBar
        }
    }

    private var hitSide: CGFloat {
        max(diameter, 44)
    }

    private var glyphColor: Color {
        switch style {
        case .glass, .quiet, .selected, .onCover: MonacoTheme.primaryText
        case .go: MonacoTheme.onAction
        }
    }

    private var drawsCircle: Bool {
        placement != .toolbar || toolbarDrawsCircle(reduceTransparency: reduceTransparency)
    }
}

private func toolbarDrawsCircle(reduceTransparency: Bool) -> Bool {
    if reduceTransparency { return true }
    if #available(iOS 26, *) { return false }
    return true
}

private struct MonacoToolbarCircle: ViewModifier {
    @MonacoReduceTransparency private var reduceTransparency

    @ViewBuilder
    func body(content: Content) -> some View {
        if toolbarDrawsCircle(reduceTransparency: reduceTransparency) {
            content.background(Circle().fill(MonacoTheme.surfaceSunken))
        } else {
            content
        }
    }
}

extension View {
    func monacoToolbarCircle() -> some View { modifier(MonacoToolbarCircle()) }
}

private struct MonacoGlassFill: ViewModifier {
    let material: MonacoMaterial
    let drawsCircle: Bool

    @ViewBuilder
    func body(content: Content) -> some View {
        if drawsCircle {
            content.monacoMaterial(material, in: Circle())
        } else {
            content
        }
    }
}

private struct MonacoGlassPressStyle: ButtonStyle {
    @Environment(\.isEnabled) private var isEnabled

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .scaleEffect(configuration.isPressed ? 0.97 : 1)
            .opacity(isEnabled ? 1 : 0.45)
            .animation(.easeOut(duration: 0.2), value: configuration.isPressed)
            .monacoPressFeedback(configuration.isPressed)
    }
}
