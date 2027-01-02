import SwiftUI

enum MonacoMenuMetrics {
    static let rowHeight: CGFloat = 50
    static let rowPadding: CGFloat = 10
    static let iconWidth: CGFloat = 26
    static let gap: CGFloat = 14
    static let groupVertical: CGFloat = 6
}

struct MonacoMenuGroup<Content: View>: View {
    @ViewBuilder let content: Content

    var body: some View {
        VStack(spacing: 0) { content }
            .padding(.vertical, MonacoMenuMetrics.groupVertical)
            .padding(.horizontal, MonacoTheme.Space.s)
            .frame(maxWidth: .infinity)
            .monacoMaterial(.solid, in: RoundedRectangle(cornerRadius: MonacoTheme.Radius.card, style: .continuous))
    }
}

struct MonacoMenuRow: View {
    let title: String
    let systemImage: String
    var value: String?
    var isPrivate = false
    var isDestructive = false

    @ScaledMetric(relativeTo: .body) private var iconWidth = MonacoMenuMetrics.iconWidth
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        HStack(spacing: MonacoMenuMetrics.gap) {
            Image(systemName: systemImage)
                .font(MonacoTheme.Typo.menu)
                .frame(width: iconWidth)
                .accessibilityHidden(true)
            labels
                .frame(maxWidth: .infinity, alignment: .leading)
            MonacoRowChevron()
        }
        .foregroundStyle(isDestructive ? MonacoTheme.destructive : MonacoTheme.primaryText)
        .padding(.horizontal, MonacoMenuMetrics.rowPadding)
        .padding(.vertical, MonacoTheme.Space.xs)
        .frame(minHeight: MonacoMenuMetrics.rowHeight)
        .contentShape(Rectangle())
        .accessibilityElement(children: .combine)
    }

    private var labels: some View {
        let layout =
            dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 0))
            : AnyLayout(HStackLayout(spacing: MonacoTheme.Space.s))
        return layout {
            Text(title)
                .font(MonacoTheme.Typo.menu)
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
            if let value {
                Text(value)
                    .font(MonacoTheme.Typo.menu.monospacedDigit())
                    .foregroundStyle(MonacoTheme.secondaryText)
                    .lineLimit(1)
                    .monacoPrivate(isPrivate)
            }
        }
    }
}
