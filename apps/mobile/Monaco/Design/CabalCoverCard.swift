import MonacoCore
import SwiftUI

enum CabalCoverCardMetrics {
    static let height: CGFloat = 168
    static let scrollerWidth: CGFloat = 262
    static let scrollerGap: CGFloat = 14
    static let faceSize: CGFloat = 28
    static let highlight = 0.4
}

struct CabalCoverCard: View {
    enum Trailing: Equatable {
        case result(pnl: String, percent: String)
        case note(String)
    }

    let id: String
    let name: String
    let pictureURL: String?
    let members: String?
    let faces: [CabalFace]
    let trailing: Trailing
    var votes = 0

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var shape: RoundedRectangle {
        RoundedRectangle(cornerRadius: MonacoTheme.Radius.card, style: .continuous)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
            HStack(alignment: .top, spacing: MonacoTheme.Space.s) {
                if let text = CrestMetrics.badgeText(votes) { badge(text) }
                Spacer(minLength: 0)
                if !faces.isEmpty {
                    MonacoFaceStack(
                        members: faces.map { .init(id: $0.id, displayName: $0.name, photoURL: $0.photoURL) },
                        size: CabalCoverCardMetrics.faceSize)
                }
            }
            Spacer(minLength: 0)
            if dynamicTypeSize.isAccessibilitySize {
                labels
                result(alignment: .leading)
            } else {
                HStack(alignment: .bottom, spacing: MonacoTheme.Space.s) {
                    labels
                    Spacer(minLength: 0)
                    result(alignment: .trailing).layoutPriority(1)
                }
            }
        }
        .padding(MonacoTheme.Space.m)
        .frame(maxWidth: .infinity, minHeight: CabalCoverCardMetrics.height, alignment: .leading)
        .background {
            CabalCover(
                cabalId: id, tint: .forGroupId(id), pictureURL: CabalMark.resolvedURL(pictureURL), style: .poster)
        }
        .overlay {
            shape.strokeBorder(
                LinearGradient(
                    colors: [MonacoTheme.onCover.opacity(CabalCoverCardMetrics.highlight), .clear], startPoint: .top,
                    endPoint: .center),
                lineWidth: 1
            )
            .allowsHitTesting(false)
        }
        .contentShape(shape)
    }

    private func badge(_ text: String) -> some View {
        Text(text)
            .font(MonacoTheme.Typo.captionStrong.monospacedDigit())
            .foregroundStyle(MonacoTheme.voteNeededLabel)
            .padding(.horizontal, MonacoTheme.Space.s)
            .frame(minWidth: CabalCoverCardMetrics.faceSize, minHeight: CabalCoverCardMetrics.faceSize)
            .monacoMaterial(.count, in: .monacoPill)
    }

    private var labels: some View {
        VStack(alignment: .leading, spacing: 0) {
            Text(name)
                .font(MonacoTheme.Typo.section)
                .foregroundStyle(MonacoTheme.primaryText)
                .lineLimit(dynamicTypeSize.isAccessibilitySize ? 2 : 1)
                .minimumScaleFactor(0.8)
            if let members {
                Text(members)
                    .font(MonacoTheme.Typo.subhead)
                    .foregroundStyle(MonacoTheme.controlText)
                    .lineLimit(1)
            }
        }
        .multilineTextAlignment(.leading)
    }

    @ViewBuilder private func result(alignment: HorizontalAlignment) -> some View {
        switch trailing {
        case .note(let text):
            Text(text)
                .font(MonacoTheme.Typo.headline)
                .foregroundStyle(MonacoTheme.controlText)
                .lineLimit(1)
        case .result(let pnl, let percent):
            VStack(alignment: alignment, spacing: 0) {
                Text(pnl)
                    .moneyFigure(.display, weight: .bold)
                    .foregroundStyle(MonacoTheme.primaryText)
                Text(percent)
                    .moneyFigure(.row)
                    .foregroundStyle(MonacoTheme.signed(percent))
            }
            .lineLimit(1)
        }
    }
}
