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

struct MonacoProfitFigure: View {
    let title: String
    let micros: Int64
    let returnBps: Int64?
    let identifier: String

    private static let figureScale: CGFloat = 0.85
    private static let centsScale: CGFloat = 0.5
    private static let pillGap: CGFloat = 10
    private static let pillPadding = EdgeInsets(top: 4, leading: 10, bottom: 4, trailing: 10)

    private var direction: PortfolioSummary.Direction { PortfolioSummary.Direction(pnlMicros: micros) }

    private var percent: String? {
        returnBps.map { PercentFormatter.format(basisPoints: $0, signed: true, fractionDigits: 1) }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Text(title)
                .font(MonacoTheme.Typo.subhead)
                .foregroundStyle(MonacoTheme.secondaryText)
            ViewThatFits(in: .horizontal) {
                HStack(spacing: Self.pillGap) { parts }
                VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) { parts }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(title)
        .accessibilityValue(spoken)
        .accessibilityIdentifier(identifier)
    }

    @ViewBuilder private var parts: some View {
        let figure = HomeFigureCopy.profit(micros: micros)
        HStack(alignment: .firstTextBaseline, spacing: 0) {
            Text(figure.whole)
            Text(figure.cents).moneyFigure(.home, scale: Self.centsScale)
        }
        .moneyFigure(.home, scale: Self.figureScale)
        .foregroundStyle(direction.figureColor)
        .lineLimit(1)
        .minimumScaleFactor(MoneyStyle.home.minimumScaleFactor)
        if let percent {
            Text(percent)
                .moneyFigure(.caption)
                .foregroundStyle(direction.figureColor)
                .lineLimit(1)
                .padding(Self.pillPadding)
                .background(direction == .down ? MonacoTheme.lossPill : MonacoTheme.profitPill, in: .monacoPill)
        }
    }

    private var spoken: String {
        let dollars = PnLSpeech.dollars(UsdAmountFormatter.format(signedMicros: micros))
        return ([dollars] + (percent.map { [PnLSpeech.percent($0)] } ?? [])).joined(separator: ", ")
    }
}

extension PortfolioSummary.Direction {
    fileprivate var figureColor: Color {
        switch self {
        case .up: MonacoTheme.profit
        case .down: MonacoTheme.loss
        case .flat: MonacoTheme.muted
        }
    }
}

struct MonacoFigureChange: View {
    let text: String
    let direction: PortfolioSummary.Direction

    private static let reach: CGFloat = 12

    var body: some View {
        Text(text)
            .font(MonacoTheme.Typo.headline.monospacedDigit())
            .foregroundStyle(direction.figureColor)
            .contentShape(.accessibility, Rectangle().inset(by: -Self.reach))
            .accessibilityElement(children: .ignore)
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
