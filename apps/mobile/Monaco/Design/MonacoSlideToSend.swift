import SwiftUI

struct MonacoSlideToSend: View {
    let title: String
    let action: () async -> Void

    @Environment(\.isEnabled) private var isEnabled
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var width: CGFloat = 0
    @State private var travel: CGFloat = 0
    @State private var isRunning = false
    @GestureState private var isDragging = false

    static let inset = (MonacoTheme.Size.slide - MonacoTheme.Size.slideDome) / 2
    static let commitShare: CGFloat = 0.85
    private static let labelInset: CGFloat = 40

    static func room(width: CGFloat) -> CGFloat {
        max(width - MonacoTheme.Size.slideDome - 2 * inset, 0)
    }

    static func travel(translation: CGFloat, width: CGFloat) -> CGFloat {
        min(max(translation, 0), room(width: width))
    }

    static func commits(travel: CGFloat, width: CGFloat) -> Bool {
        let room = room(width: width)
        return room > 0 && travel >= room * commitShare
    }

    private var isActive: Bool { isEnabled && !isRunning }

    private var labelOpacity: Double {
        let room = Self.room(width: width)
        return room > 0 ? 1 - Double(min(travel / room, 1)) : 1
    }

    var body: some View {
        Text(title)
            .font(MonacoTheme.Typo.headline)
            .foregroundStyle(isEnabled || isRunning ? MonacoTheme.primaryText : MonacoTheme.disabledLabel)
            .multilineTextAlignment(.center)
            .opacity(isRunning ? 1 : labelOpacity)
            .padding(.leading, isRunning ? 0 : Self.labelInset)
            .padding(.horizontal, MonacoTheme.Size.slideDome / 2)
            .frame(maxWidth: .infinity, minHeight: MonacoTheme.Size.slide)
            .monacoMaterial(
                .goTrack, in: RoundedRectangle(cornerRadius: MonacoTheme.Size.slide / 2, style: .continuous)
            )
            .overlay(alignment: .leading) { dome }
            .onGeometryChange(for: CGFloat.self) {
                $0.size.width
            } action: {
                width = $0
            }
            .sensoryFeedback(.impact(weight: .medium), trigger: isRunning) { _, running in running }
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(title)
            .accessibilityHint("Double tap to send")
            .accessibilityAddTraits(.isButton)
            .accessibilityAction { commit() }
    }

    private var dome: some View {
        MonacoDome(size: MonacoTheme.Size.slideDome, isGo: true) {
            if isRunning {
                ProgressView().tint(MonacoTheme.primaryText)
            } else {
                Image(systemName: "chevron.right").font(MonacoTheme.Typo.section)
                    .dynamicTypeSize(...DynamicTypeSize.xLarge)
            }
        }
        .opacity(isEnabled || isRunning ? 1 : 0.45)
        .contentShape(Circle())
        .offset(x: Self.inset + travel)
        .gesture(drag, isEnabled: isActive)
        .onChange(of: isDragging) { _, dragging in
            if !dragging, !isRunning { release() }
        }
    }

    private var drag: some Gesture {
        DragGesture(minimumDistance: 0, coordinateSpace: .global)
            .updating($isDragging) { _, dragging, _ in dragging = true }
            .onChanged { travel = Self.travel(translation: $0.translation.width, width: width) }
            .onEnded {
                let travel = Self.travel(translation: $0.translation.width, width: width)
                if Self.commits(travel: travel, width: width) { commit() }
            }
    }

    private func commit() {
        guard isActive else { return }
        isRunning = true
        travel = Self.room(width: width)
        Task {
            await action()
            isRunning = false
            release()
        }
    }

    private func release() {
        withAnimation(reduceMotion ? nil : .spring(duration: MonacoTheme.Motion.change)) { travel = 0 }
    }
}
