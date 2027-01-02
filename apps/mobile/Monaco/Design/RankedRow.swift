import MonacoCore
import SwiftUI

enum RankedRowMetrics {
    static let rankWidth: CGFloat = 26
    static let faceSize: CGFloat = 44
    static let avatarSize: CGFloat = 40
    static let verticalPadding: CGFloat = 10
    static let columnGap: CGFloat = MonacoTheme.Space.sm
    static let minHeight: CGFloat = MonacoTheme.Size.row
    static let bandInset: CGFloat = MonacoTheme.Space.s
    static let figureWidth: CGFloat = 72
    static let ruleInset = MonacoTheme.Space.gutter + rankWidth + columnGap + faceSize
}

enum RankedRowSpeech {
    static func ordinal(_ rank: Int) -> String {
        let formatter = NumberFormatter()
        formatter.numberStyle = .ordinal
        formatter.locale = Locale(identifier: "en_US")
        return formatter.string(from: NSNumber(value: rank)) ?? "\(rank)"
    }

    static func spoken(rank: Int, name: String, isYou: Bool, pnl: String, percent: String) -> String {
        let result = "\(PnLSpeech.dollars(pnl)), \(PnLSpeech.percent(percent))"
        return "\(ordinal(rank)). \(isYou ? "You" : name). \(result)."
    }
}

struct RankedRow<Leading: View>: View {
    let rank: Int
    let name: String
    var isYou = false
    let pnl: String
    let percent: String
    let direction: PortfolioSummary.Direction
    var line: [CurvePoint]?
    var isLast = false
    @ViewBuilder let leading: Leading

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var isStacked: Bool { dynamicTypeSize.isAccessibilitySize }

    var body: some View {
        Group {
            if isStacked {
                VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
                    HStack(spacing: RankedRowMetrics.columnGap) { lead }
                    figures(alignment: .leading)
                }
            } else {
                HStack(spacing: RankedRowMetrics.columnGap) {
                    lead
                    if let line, line.count > 1 { MonacoMiniRibbon(points: line, direction: direction) }
                    figures(alignment: .trailing)
                        .frame(minWidth: RankedRowMetrics.figureWidth, alignment: .trailing)
                        .layoutPriority(1)
                }
            }
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .padding(.vertical, RankedRowMetrics.verticalPadding)
        .frame(maxWidth: .infinity, minHeight: RankedRowMetrics.minHeight, alignment: .leading)
        .background {
            if isYou {
                Color.clear
                    .monacoMaterial(
                        .raised, in: RoundedRectangle(cornerRadius: MonacoTheme.Radius.inner, style: .continuous)
                    )
                    .padding(.horizontal, RankedRowMetrics.bandInset)
            }
        }
        .overlay(alignment: .bottom) {
            if !isYou, !isLast {
                MonacoRule()
                    .padding(.leading, isStacked ? MonacoTheme.Space.gutter : RankedRowMetrics.ruleInset)
                    .padding(.trailing, MonacoTheme.Space.gutter)
            }
        }
        .contentShape(Rectangle())
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(
            RankedRowSpeech.spoken(rank: rank, name: name, isYou: isYou, pnl: pnl, percent: percent))
    }

    @ViewBuilder private var lead: some View {
        Text("\(rank)")
            .font(MonacoTheme.Typo.rank)
            .foregroundStyle(MonacoTheme.secondaryText)
            .lineLimit(1)
            .fixedSize()
            .frame(minWidth: RankedRowMetrics.rankWidth)
        leading.frame(width: RankedRowMetrics.faceSize, height: RankedRowMetrics.faceSize)
        Text(isYou ? "You" : name)
            .font(MonacoTheme.Typo.headline)
            .foregroundStyle(MonacoTheme.primaryText)
            .lineLimit(isStacked ? 3 : 1)
            .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func figures(alignment: HorizontalAlignment) -> some View {
        VStack(alignment: alignment, spacing: 0) {
            Text(pnl)
                .moneyFigure(.row)
                .foregroundStyle(MonacoTheme.primaryText)
            Text(percent)
                .font(MonacoTheme.Typo.subhead.monospacedDigit())
                .foregroundStyle(MonacoTheme.signed(percent))
                .monacoPrivate()
        }
        .lineLimit(1)
    }
}

struct RankedRowSkeleton: View {
    private static let nameWidth: CGFloat = 120

    var body: some View {
        HStack(spacing: RankedRowMetrics.columnGap) {
            Color.clear.frame(width: RankedRowMetrics.rankWidth, height: 1)
            SkeletonBlock(
                width: RankedRowMetrics.faceSize, height: RankedRowMetrics.faceSize,
                radius: RankedRowMetrics.faceSize / 2)
            SkeletonBlock(
                width: Self.nameWidth, height: SkeletonMetrics.lineHeight, radius: SkeletonMetrics.lineRadius)
            Spacer(minLength: 0)
            SkeletonBlock(
                width: RankedRowMetrics.figureWidth, height: SkeletonMetrics.lineHeight,
                radius: SkeletonMetrics.lineRadius)
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .frame(minHeight: RankedRowMetrics.minHeight)
    }
}
