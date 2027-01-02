import Foundation

public struct CabalTradeRow: Identifiable, Equatable, Sendable {
    public let id: String
    public let symbol: String
    public let title: String
    public let detail: String
    public let amount: String?
    public let isDone: Bool

    public init?(_ proposal: ProposalSummary, now: Date, calendar: Calendar = .current, locale: Locale = .current) {
        guard !proposal.isRule, proposal.status != .open else { return nil }
        let ticker = AssetSymbolFormatter.display(proposal.symbol)
        let isSell = proposal.kind == "sell"
        id = proposal.id
        symbol = proposal.symbol
        isDone = proposal.status == .executed
        title = isDone ? "\(isSell ? "Sold" : "Bought") \(ticker)" : "\(isSell ? "Sell" : "Buy") \(ticker)"
        detail =
            switch proposal.status {
            case .open, .executed:
                Self.day(proposal.swap?.filledAt ?? proposal.createdAt, now: now, calendar: calendar, locale: locale)
            case .passed: isSell ? "Selling" : "Buying"
            case .failed: "Didn't pass"
            case .expired: "Expired"
            case .withdrawn: "Withdrawn"
            case .voided: "Voided by Monaco"
            case .executionBlocked: "Couldn't \(isSell ? "sell" : "buy")"
            }
        amount = (proposal.swap?.usdcMicros ?? proposal.usdcMicros).map(UsdAmountFormatter.format(micros:))
    }

    private static func day(_ date: Date, now: Date, calendar: Calendar, locale: Locale) -> String {
        let isSameYear = calendar.isDate(date, equalTo: now, toGranularity: .year)
        return SharedFormatters.string(
            from: date, pattern: .template(isSameYear ? "MMMd" : "yMMMd"), locale: locale, calendar: calendar)
    }
}
