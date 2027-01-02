import MonacoAPI
import MonacoCore
import SwiftUI

struct AssetDetailHeader: View {
    let detail: AssetDetailPresentation
    let model: AssetDetailClientModel
    let scrub: AssetScrubHeader?
    let priceTick: MonacoPriceTick?

    private static let logoSize: CGFloat = 48
    private static let centsScale: CGFloat = 0.56

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            summary
            notices
            session
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
    }

    private var summary: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.sm) {
            identity
            VStack(alignment: .leading, spacing: 0) {
                price
                change
                afterHours
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Self.spokenSummary(detail: detail, scrub: scrub))
        .accessibilityIdentifier("asset-detail-header")
    }

    static func spokenSummary(detail: AssetDetailPresentation, scrub: AssetScrubHeader?) -> String {
        if let scrub { return "\(detail.name), \(scrub.price), \(scrub.caption)" }
        guard let move = detail.todayMove else {
            return detail.priceMicros.map { "\(detail.name), \(UsdAmountFormatter.format(micros: $0))" } ?? detail.name
        }
        let spoken = "\(detail.name), \(move.speech(priceMicros: detail.priceMicros))"
        guard let afterHours = detail.afterHoursMove else { return spoken }
        return "\(spoken), \(afterHours.speech)"
    }

    private var identity: some View {
        HStack(spacing: MonacoTheme.Space.sm) {
            StockMark(
                symbol: detail.symbol, displayName: detail.name, assetKind: detail.kind, size: Self.logoSize,
                logoURL: detail.market.logoURL)
            VStack(alignment: .leading, spacing: 0) {
                Text(detail.name)
                    .font(MonacoTheme.Typo.title)
                    .foregroundStyle(MonacoTheme.primaryText)
                    .lineLimit(2)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("asset-detail-name")
                Text(detail.ticker)
                    .font(MonacoTheme.Typo.subhead)
                    .foregroundStyle(MonacoTheme.secondaryText)
            }
            Spacer(minLength: 0)
        }
    }

    @ViewBuilder private var notices: some View {
        let shown = model.notices
        if !shown.isEmpty {
            VStack(spacing: MonacoTheme.Space.s) {
                ForEach(Array(shown.enumerated()), id: \.offset) { _, notice in
                    MonacoNotice(.warn, message: notice.text)
                }
            }
            .padding(.top, MonacoTheme.Space.sm)
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("asset-detail-notices")
        }
    }

    private var price: some View {
        let text = scrub?.price ?? detail.priceMicros.map { UsdAmountFormatter.format(micros: $0) } ?? "—"
        let parts = Self.heroParts(text)
        return HStack(alignment: .firstTextBaseline, spacing: 0) {
            Text(verbatim: parts.whole)
            Text(verbatim: parts.cents)
                .moneyFont(.home, scale: Self.centsScale)
                .foregroundStyle(MonacoTheme.secondaryText)
        }
        .moneyFont(.home)
        .foregroundStyle(MonacoTheme.primaryText)
        .lineLimit(1)
        .minimumScaleFactor(MoneyStyle.home.minimumScaleFactor)
        .priceTickFlash(
            scrub == nil ? priceTick : nil,
            in: RoundedRectangle(cornerRadius: MonacoTheme.Radius.chip, style: .continuous),
            expand: MonacoTheme.Space.xs
        )
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(text)
        .accessibilityAddTraits(.isStaticText)
        .accessibilityIdentifier("asset-detail-price")
    }

    static func heroParts(_ text: String) -> (whole: String, cents: String) {
        guard let point = text.lastIndex(of: ".") else { return (text, "") }
        return (String(text[..<point]), String(text[point...]))
    }

    @ViewBuilder private var change: some View {
        if let scrub {
            scrubLine(basisPoints: scrub.basisPoints, caption: scrub.caption)
        } else if let move = detail.todayMove {
            Text(move.line)
                .font(MonacoTheme.Typo.subhead.monospacedDigit())
                .foregroundStyle(move.isLoss ? MonacoTheme.loss : MonacoTheme.profit)
                .lineLimit(1)
                .minimumScaleFactor(0.8)
                .accessibilityIdentifier("asset-detail-range-change")
        }
    }

    @ViewBuilder private var afterHours: some View {
        if scrub == nil, let move = detail.afterHoursMove {
            Text(move.line)
                .font(MonacoTheme.Typo.subhead.monospacedDigit())
                .foregroundStyle(move.isLoss ? MonacoTheme.loss : MonacoTheme.profit)
                .lineLimit(1)
                .minimumScaleFactor(0.8)
                .accessibilityIdentifier("asset-detail-after-hours")
        }
    }

    private func scrubLine(basisPoints: Int64?, caption: String) -> some View {
        HStack(spacing: MonacoTheme.Space.sm) {
            if let basisPoints {
                MarketsDayChange(basisPoints: basisPoints).font(MonacoTheme.Typo.subhead.monospacedDigit())
            }
            Text(caption).font(MonacoTheme.Typo.subhead).foregroundStyle(MonacoTheme.secondaryText)
        }
        .accessibilityIdentifier("asset-detail-range-change")
    }

    @ViewBuilder private var session: some View {
        if detail.market.showsSessionChip {
            let status = detail.market.status
            let start = WallClock.now()
            let changes = MarketSessionCopy.nextChange(for: status, after: start).map { [start, $0] } ?? [start]
            TimelineView(.explicit(changes)) { context in
                if let copy = MarketSessionCopy.chip(for: status, now: context.date), !copy.isLive {
                    MarketSessionChip(session: copy)
                        .accessibilityIdentifier("asset-detail-session")
                        .padding(.top, MonacoTheme.Space.s)
                }
            }
        }
    }
}
