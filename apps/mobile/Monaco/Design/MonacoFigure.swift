import MonacoCore
import SwiftUI

struct MonacoFigure: View {
    let title: String
    let micros: Int64
    let identifier: String

    var body: some View {
        let parts = HomeFigureCopy.netWorth(micros: micros)
        VStack(alignment: .leading, spacing: 0) {
            Text(title)
                .font(MonacoTheme.Typo.subhead)
                .foregroundStyle(MonacoTheme.secondaryText)
            HStack(alignment: .firstTextBaseline, spacing: 0) {
                Text(parts.whole).foregroundStyle(MonacoTheme.ink)
                Text(parts.cents).moneyFigure(.home, scale: 0.56).foregroundStyle(MonacoTheme.secondaryText)
            }
            .moneyFigure(.home)
            .lineLimit(1)
            .minimumScaleFactor(MoneyStyle.home.minimumScaleFactor)
            .accessibilityIdentifier(identifier)
        }
        .contentShape(Rectangle())
    }
}

struct MonacoFigureChange: View {
    let text: String
    let direction: PortfolioSummary.Direction

    private static let reach: CGFloat = 12

    var body: some View {
        Text(text)
            .font(MonacoTheme.Typo.headline.monospacedDigit())
            .foregroundStyle(color)
            .contentShape(.accessibility, Rectangle().inset(by: -Self.reach))
            .accessibilityElement(children: .ignore)
    }

    private var color: Color {
        switch direction {
        case .up: MonacoTheme.profit
        case .down: MonacoTheme.loss
        case .flat: MonacoTheme.muted
        }
    }
}

struct MonacoFigureSkeleton: View {
    private static let figureWidth: CGFloat = 180
    private static let lineWidth: CGFloat = 140

    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
            Text(" ").font(MonacoTheme.Typo.subhead)
                .skeletonBar(width: Self.lineWidth, radius: MonacoTheme.Radius.chip)
            Text(UsdAmountFormatter.format(micros: 0))
                .moneyFigure(.home)
                .skeletonBar(width: Self.figureWidth)
            Text(" ").font(MonacoTheme.Typo.headline)
                .skeletonBar(width: Self.lineWidth, radius: MonacoTheme.Radius.chip)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement()
    }
}
