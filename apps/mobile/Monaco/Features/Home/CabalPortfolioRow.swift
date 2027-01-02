import MonacoCore
import SwiftUI

struct CabalPortfolioRow: View {
    let row: HomeCabalRow
    let votes: Int
    let votesText: String?
    var isLast = false

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @ScaledMetric(relativeTo: .body) private var figureWidth: CGFloat = 84

    var body: some View {
        NavigationLink(value: AnyAppRoute(CabalRoute(id: row.id))) {
            MonacoRow(
                title: row.name, subtitle: UsdAmountFormatter.format(flooredMicros: row.valueMicros), isLast: isLast
            ) {
                lead
            } trailing: {
                HStack(spacing: MonacoTheme.Space.m) {
                    if row.isFunded, !dynamicTypeSize.isAccessibilitySize { CabalWeekLine(cabalID: row.id) }
                    VStack(alignment: .trailing, spacing: 0) {
                        if let pnlMicros = row.pnlMicros {
                            Text(UsdAmountFormatter.format(signedMicros: pnlMicros))
                                .moneyFigure(.row)
                                .foregroundStyle(MonacoTheme.ink)
                            returnText
                        }
                        if let note = row.noteText(now: .now) {
                            Text(note)
                                .font(MonacoTheme.Typo.caption)
                                .foregroundStyle(MonacoTheme.secondaryText)
                                .accessibilityIdentifier("cabal-row-\(row.id)-note")
                        }
                    }
                    .frame(minWidth: figureWidth, alignment: .trailing)
                }
            }
        }
        .buttonStyle(.monacoRow)
        .accessibilityValue(row.spoken(votesText: votesText))
        .accessibilityIdentifier("cabal-row-\(row.id)")
    }

    @ViewBuilder private var lead: some View {
        let mark = CabalMark(groupId: row.id, name: row.name, size: .row, pictureUrl: row.pictureURL)
        if dynamicTypeSize.isAccessibilitySize {
            VStack(spacing: MonacoTheme.Space.xs) {
                mark
                if let text = CrestMetrics.badgeText(votes) {
                    Text(text)
                        .font(MonacoTheme.Typo.captionStrong)
                        .foregroundStyle(MonacoTheme.voteNeededLabel)
                        .padding(.horizontal, MonacoTheme.Space.xs)
                        .background(MonacoTheme.voteNeededFill, in: Capsule())
                        .accessibilityHidden(true)
                }
            }
        } else {
            mark.crestBadge(votes)
        }
    }

    @ViewBuilder private var returnText: some View {
        PercentText(percentReturn: row.returnText, style: .caption)
    }
}

private struct CabalWeekLine: View {
    let cabalID: String
    @Environment(AppEnvironment.self) private var environment
    @State private var model: ValueChartModel?

    var body: some View {
        Group {
            if let curve = model?.curve, let series = SparklineSeries(usdcMicros: curve.plotted(.nav).map(\.value)) {
                Sparkline(series: series, tone: curve.change(.nav)?.direction.pnlTone ?? .flat)
            } else {
                Color.clear.frame(width: Sparkline.rowWidth, height: 1)
            }
        }
        .task {
            guard model == nil else { return }
            let created = ValueChartModel(
                subjects: [.cabal(id: cabalID)], ranges: [.oneWeek], range: .oneWeek, api: environment.api,
                hints: environment.hints)
            model = created
            await created.load()
        }
    }
}

struct HomeInviteCabalRow: View {
    let row: HomeInviteRow
    var isLast = false
    let open: () -> Void

    var body: some View {
        Button(action: open) {
            MonacoRow(title: row.name, subtitle: row.subtitle, isLast: isLast) {
                CabalMark(
                    groupId: row.invite.cabalID, name: row.name, size: .row, pictureUrl: row.invite.pictureURL)
            } trailing: {
                Text("Invited")
                    .font(MonacoTheme.Typo.caption)
                    .foregroundStyle(MonacoTheme.secondaryText)
            }
        }
        .buttonStyle(.monacoRow)
        .accessibilityIdentifier("home-invited-\(row.invite.cabalID)")
    }
}
