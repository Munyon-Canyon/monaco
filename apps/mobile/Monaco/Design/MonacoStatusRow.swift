import MonacoCore
import SwiftUI

struct MonacoStatusRow: View {
    let icon: MonacoIcon
    let title: String
    let detail: String
    let actionTitle: String
    let actionIdentifier: String
    let action: () -> Void

    private static let radius: CGFloat = 22
    private static let wash: Double = 0.05

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: Self.radius, style: .continuous)
        let layout =
            dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: MonacoTheme.Space.sm))
            : AnyLayout(HStackLayout(spacing: MonacoTheme.Space.sm))
        layout {
            SunkenGlyphMark(icon: icon)
            VStack(alignment: .leading, spacing: 0) {
                Text(title)
                    .font(MonacoTheme.Typo.headline)
                    .foregroundStyle(MonacoTheme.primaryText)
                Text(detail)
                    .font(MonacoTheme.Typo.subhead)
                    .foregroundStyle(MonacoTheme.secondaryText)
            }
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityElement(children: .combine)
            Button(actionTitle, action: action)
                .buttonStyle(.monacoCompact)
                .accessibilityIdentifier(actionIdentifier)
        }
        .padding(MonacoTheme.Space.sm)
        .background(MonacoTheme.primaryText.opacity(Self.wash), in: shape)
        .overlay(shape.strokeBorder(MonacoTheme.border, lineWidth: 1))
        .accessibilityElement(children: .contain)
    }
}

struct MonacoOfflineRow: View {
    let loadedAt: Date?
    var now = Date()
    let retry: () -> Void

    var body: some View {
        MonacoStatusRow(
            icon: .offline, title: OfflineCopy.title, detail: OfflineCopy.detail(loadedAt: loadedAt, now: now),
            actionTitle: OfflineCopy.retry, actionIdentifier: "offline-retry", action: retry
        )
        .accessibilityIdentifier("offline-row")
    }
}
