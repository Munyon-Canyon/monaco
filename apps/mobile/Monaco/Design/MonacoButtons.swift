import SwiftUI

/// Shared press feel: scale 0.97 on a short spring, none under Reduce Motion.
private struct MonacoPressEffect: ViewModifier {
    let isPressed: Bool
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    func body(content: Content) -> some View {
        content
            .scaleEffect(isPressed && !reduceMotion ? 0.97 : 1)
            .opacity(isPressed && reduceMotion ? 0.8 : 1)
            .animation(reduceMotion ? nil : .spring(response: 0.25, dampingFraction: 0.8), value: isPressed)
    }
}

private struct MonacoButtonFullWidthKey: EnvironmentKey {
    static let defaultValue = true
}

extension EnvironmentValues {
    var monacoButtonFullWidth: Bool {
        get { self[MonacoButtonFullWidthKey.self] }
        set { self[MonacoButtonFullWidthKey.self] = newValue }
    }
}

extension View {
    /// Full width is the default for the monaco button styles; `false` opts out and sizes the capsule to its label.
    func monacoFullWidthButtons(_ enabled: Bool = true) -> some View {
        environment(\.monacoButtonFullWidth, enabled)
    }
}

enum MonacoButtonMetrics {
    static let minimumHeight = MonacoTheme.Size.button
    static let horizontalPadding: CGFloat = 20
    static let verticalPadding: CGFloat = 10
    static let iconSize: CGFloat = 17
    static let iconGap: CGFloat = 8
    static let compactHeight = MonacoTheme.Size.buttonSmall
    static let compactMinWidth: CGFloat = 82
    static let hitTarget: CGFloat = 44
}

private enum MonacoButtonKind {
    case regular
    case small
    case deposit

    var visualHeight: CGFloat {
        switch self {
        case .regular: MonacoButtonMetrics.minimumHeight
        case .small, .deposit: MonacoButtonMetrics.compactHeight
        }
    }

    var horizontalPadding: CGFloat {
        switch self {
        case .regular: MonacoButtonMetrics.horizontalPadding
        case .small, .deposit: 14
        }
    }

    var verticalPadding: CGFloat {
        self == .regular ? MonacoButtonMetrics.verticalPadding : MonacoTheme.Space.xs
    }

    var font: Font {
        self == .regular ? MonacoTheme.Typo.button : MonacoTheme.Typo.subheadStrong
    }
}

private struct MonacoButtonLabelStyle: LabelStyle {
    @ScaledMetric(relativeTo: .body) private var iconSize = MonacoButtonMetrics.iconSize

    func makeBody(configuration: Configuration) -> some View {
        HStack(spacing: MonacoButtonMetrics.iconGap) {
            configuration.icon.font(.system(size: iconSize, weight: .semibold))
            configuration.title
        }
    }
}

private struct MonacoButtonChrome: ViewModifier {
    let material: MonacoMaterial
    var disabledMaterial = MonacoMaterial.glassOff
    let label: Color
    let isPressed: Bool
    var kind = MonacoButtonKind.regular
    var tapsOnPress = false

    @Environment(\.isEnabled) private var isEnabled
    @Environment(\.monacoButtonFullWidth) private var fullWidth
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var sink: CGFloat { isPressed ? MonacoTheme.Size.buttonSink : 0 }

    func body(content: Content) -> some View {
        content
            .labelStyle(MonacoButtonLabelStyle())
            .font(kind.font)
            .lineLimit(dynamicTypeSize >= .xxxLarge ? nil : 1)
            .minimumScaleFactor(0.9)
            .fixedSize(horizontal: false, vertical: true)
            .multilineTextAlignment(.center)
            .foregroundStyle(isEnabled ? label : MonacoTheme.disabledLabel)
            .padding(.horizontal, kind.horizontalPadding)
            .padding(.vertical, kind.verticalPadding)
            .frame(
                minWidth: kind == .deposit ? MonacoButtonMetrics.compactMinWidth : nil,
                maxWidth: fullWidth && kind == .regular ? .infinity : nil,
                minHeight: kind.visualHeight
            )
            .monacoMaterial(
                isEnabled ? material : disabledMaterial, in: .monacoPill,
                depth: MonacoTheme.Size.buttonEdge - sink
            )
            .offset(y: sink)
            .animation(reduceMotion ? nil : .easeOut(duration: MonacoTheme.Motion.sink), value: isPressed)
            .frame(minHeight: MonacoButtonMetrics.hitTarget)
            .contentShape(Rectangle())
            .sensoryFeedback(.impact(weight: .light), trigger: isPressed) { _, pressed in tapsOnPress && pressed }
    }
}

struct MonacoPrimaryButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label.modifier(
            MonacoButtonChrome(
                material: .go, disabledMaterial: .goOff, label: MonacoTheme.primaryButtonLabel,
                isPressed: configuration.isPressed, tapsOnPress: true))
    }
}

struct MonacoSecondaryButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label.modifier(
            MonacoButtonChrome(
                material: .glass, label: MonacoTheme.secondaryButtonLabel, isPressed: configuration.isPressed))
    }
}

struct MonacoOutlineButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        MonacoSecondaryButtonStyle().makeBody(configuration: configuration)
    }
}

struct MonacoDestructiveButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label.modifier(
            MonacoButtonChrome(
                material: .quiet, label: MonacoTheme.loss, isPressed: configuration.isPressed))
    }
}

struct MonacoStopButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label.modifier(
            MonacoButtonChrome(
                material: .stop, label: MonacoTheme.primaryButtonLabel, isPressed: configuration.isPressed,
                tapsOnPress: true))
    }
}

struct MonacoCompactButtonStyle: ButtonStyle {
    var isProminent = false
    var isQuiet = false

    private var label: Color {
        if isProminent { return MonacoTheme.primaryButtonLabel }
        return isQuiet ? MonacoTheme.secondaryText : MonacoTheme.secondaryButtonLabel
    }

    func makeBody(configuration: Configuration) -> some View {
        configuration.label.modifier(
            MonacoButtonChrome(
                material: isProminent ? .go : .glass,
                disabledMaterial: isProminent ? .goOff : .glassOff,
                label: label,
                isPressed: configuration.isPressed, kind: isProminent ? .deposit : .small))
    }
}

extension ButtonStyle where Self == MonacoPrimaryButtonStyle {
    static var monacoPrimary: MonacoPrimaryButtonStyle { MonacoPrimaryButtonStyle() }
}

extension ButtonStyle where Self == MonacoSecondaryButtonStyle {
    static var monacoSecondary: MonacoSecondaryButtonStyle { MonacoSecondaryButtonStyle() }
}

extension ButtonStyle where Self == MonacoOutlineButtonStyle {
    static var monacoOutline: MonacoOutlineButtonStyle { MonacoOutlineButtonStyle() }
}

extension ButtonStyle where Self == MonacoDestructiveButtonStyle {
    static var monacoDestructive: MonacoDestructiveButtonStyle { MonacoDestructiveButtonStyle() }
}

extension ButtonStyle where Self == MonacoStopButtonStyle {
    static var monacoStop: MonacoStopButtonStyle { MonacoStopButtonStyle() }
}

extension ButtonStyle where Self == MonacoCompactButtonStyle {
    static var monacoCompact: MonacoCompactButtonStyle { MonacoCompactButtonStyle() }
    static var monacoCompactQuiet: MonacoCompactButtonStyle { MonacoCompactButtonStyle(isQuiet: true) }
    static var monacoCompactProminent: MonacoCompactButtonStyle { MonacoCompactButtonStyle(isProminent: true) }
}

struct MonacoTextButtonStyle: ButtonStyle {
    var showsChevron = false

    @Environment(\.isEnabled) private var isEnabled
    @ScaledMetric(relativeTo: .footnote) private var chevronSize: CGFloat = 13

    func makeBody(configuration: ButtonStyleConfiguration) -> some View {
        HStack(spacing: MonacoTheme.Space.xs) {
            configuration.label
            if showsChevron {
                Image(systemName: "chevron.right")
                    .font(.system(size: chevronSize, weight: .semibold))
                    .accessibilityHidden(true)
            }
        }
        .font(MonacoTheme.Typo.subhead)
        .foregroundStyle(isEnabled ? MonacoTheme.tint : MonacoTheme.disabledLabel)
        .frame(minWidth: MonacoButtonMetrics.hitTarget, minHeight: MonacoButtonMetrics.hitTarget)
        .contentShape(Rectangle())
        .opacity(configuration.isPressed ? 0.6 : 1)
    }
}

extension ButtonStyle where Self == MonacoTextButtonStyle {
    static var monacoText: MonacoTextButtonStyle { MonacoTextButtonStyle() }
    static func monacoText(chevron: Bool) -> MonacoTextButtonStyle { MonacoTextButtonStyle(showsChevron: chevron) }
}

struct MonacoLoadMoreButtonStyle: ButtonStyle {
    @Environment(\.isEnabled) private var isEnabled

    func makeBody(configuration: ButtonStyleConfiguration) -> some View {
        configuration.label
            .font(MonacoTheme.Typo.caption)
            .foregroundStyle(isEnabled ? MonacoTheme.secondaryText : MonacoTheme.disabledLabel)
            .multilineTextAlignment(.center)
            .frame(maxWidth: .infinity, minHeight: MonacoButtonMetrics.minimumHeight)
            .contentShape(Rectangle())
            .opacity(configuration.isPressed ? 0.6 : 1)
    }
}

extension ButtonStyle where Self == MonacoLoadMoreButtonStyle {
    static var monacoLoadMore: MonacoLoadMoreButtonStyle { MonacoLoadMoreButtonStyle() }
}

struct SubmitLabel: View {
    let isWorking: Bool
    let idle: String
    let working: String
    let tint: Color

    init(isWorking: Bool, idle: String, working: String, tint: Color = MonacoTheme.primaryButtonLabel) {
        self.isWorking = isWorking
        self.idle = idle
        self.working = working
        self.tint = tint
    }

    var body: some View {
        HStack(spacing: MonacoTheme.Space.s) {
            if isWorking {
                ProgressView().tint(tint)
            }
            Text(isWorking ? working : idle)
        }
        .frame(maxWidth: .infinity)
    }
}

struct MonacoDockBackground: View {
    @MonacoReduceTransparency private var reduceTransparency

    @ViewBuilder
    var body: some View {
        if reduceTransparency {
            Rectangle().fill(MonacoTheme.canvas)
        } else {
            Rectangle().fill(.bar)
        }
    }
}

struct BottomCTA<Content: View>: View {
    private let caption: String?
    private let content: Content
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    init(caption: String? = nil, @ViewBuilder content: () -> Content) {
        self.caption = caption
        self.content = content()
    }

    var body: some View {
        let layout =
            dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(spacing: MonacoTheme.Space.s))
            : AnyLayout(HStackLayout(spacing: MonacoTheme.Space.sm))
        VStack(spacing: MonacoTheme.Space.s) {
            layout {
                content
            }
            if let caption {
                Text(caption)
                    .font(MonacoTheme.Typo.caption)
                    .foregroundStyle(MonacoTheme.secondaryText)
                    .multilineTextAlignment(.center)
                    .frame(maxWidth: .infinity)
            }
        }
        .frame(maxWidth: .infinity)
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .padding(.top, MonacoTheme.Space.sm)
        .padding(.bottom, MonacoTheme.Space.s)
        .background { MonacoDockBackground().ignoresSafeArea(edges: .bottom) }
    }
}

/// Ceilings for `CircleAction`'s disc and glyph.
///
enum CircleActionMetrics {
    static let baseDiscSize: CGFloat = 44

    static let baseGlyphSize: CGFloat = 22

    static let maximumDiscSize: CGFloat = 64

    static let maximumGlyphSize: CGFloat = 30

    static let minimumTileWidth: CGFloat = 66

    static let minimumTileHeight: CGFloat = 72

    static let disabledOpacity = 0.35

    static let maximumLabelSize = DynamicTypeSize.accessibility2

    static func discSize(scaled: CGFloat) -> CGFloat { min(scaled, maximumDiscSize) }

    static func glyphSize(scaled: CGFloat) -> CGFloat { min(scaled, maximumGlyphSize) }
}

struct CircleAction: View {
    private let title: String
    private let systemImage: String
    private let action: () -> Void

    @Environment(\.isEnabled) private var isEnabled
    @ScaledMetric(relativeTo: .footnote) private var scaledDiscSize = CircleActionMetrics.baseDiscSize
    @ScaledMetric(relativeTo: .footnote) private var scaledGlyphSize = CircleActionMetrics.baseGlyphSize

    private var discSize: CGFloat { CircleActionMetrics.discSize(scaled: scaledDiscSize) }

    private var glyphSize: CGFloat { CircleActionMetrics.glyphSize(scaled: scaledGlyphSize) }

    init(_ title: String, systemImage: String, action: @escaping () -> Void) {
        self.title = title
        self.systemImage = systemImage
        self.action = action
    }

    var body: some View {
        Button {
            Haptics.tap()
            action()
        } label: {
            VStack(spacing: MonacoTheme.Space.s) {
                Image(systemName: systemImage)
                    .font(.system(size: glyphSize, weight: .medium))
                    .foregroundStyle(MonacoTheme.brand)
                    .frame(width: discSize, height: discSize)
                    .monacoMaterial(.glass, in: Circle())
                Text(title)
                    .font(MonacoTheme.Typo.caption)
                    .foregroundStyle(MonacoTheme.primaryText)
                    .lineLimit(2)
                    .multilineTextAlignment(.center)
                    .minimumScaleFactor(0.8)
                    .dynamicTypeSize(...CircleActionMetrics.maximumLabelSize)
            }
            .frame(
                minWidth: CircleActionMetrics.minimumTileWidth,
                minHeight: CircleActionMetrics.minimumTileHeight
            )
            .opacity(isEnabled ? 1 : CircleActionMetrics.disabledOpacity)
            .contentShape(Rectangle())
        }
        .buttonStyle(CircleActionPressStyle())
        .accessibilityLabel(title)
    }
}

private struct CircleActionPressStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .modifier(MonacoPressEffect(isPressed: configuration.isPressed))
    }
}

struct MonacoButtonPair<Content: View>: View {
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @ViewBuilder let content: Content

    var body: some View {
        let layout =
            dynamicTypeSize >= .xxLarge
            ? AnyLayout(VStackLayout(spacing: MonacoTheme.Space.s))
            : AnyLayout(HStackLayout(spacing: MonacoTheme.Space.s))
        layout { content }
    }
}
