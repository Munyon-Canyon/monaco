import Foundation
import MonacoAPI

public enum ProposalResultCopy {
    public enum Seal: Equatable, Sendable { case passed, failed, neutral }
    public enum FillUnit: Equatable, Sendable {
        case shares
        case tokens
        case ticker(String)
    }
    public enum Action: Equatable, Sendable { case share, proposeAgain }

    public struct TradeRow: Equatable, Sendable {
        public let title: String
        public let subtitle: String
        public let trailing: String?
        public let tone: ProposalStats.Tone
    }

    public struct Row: Equatable, Sendable {
        public let title: String
        public let subtitle: String?
    }

    private static let posix = Locale(identifier: "en_US_POSIX")

    private static func passes(_ status: ProposalStatus) -> Bool {
        status == .passed || status == .executed || status == .executionBlocked
    }

    public static func headline(status: ProposalStatus) -> String {
        switch status {
        case .passed, .executed, .executionBlocked: "Passed"
        case .failed: "Didn\u{2019}t pass"
        case .expired: "Expired"
        case .withdrawn: "Withdrawn"
        case .voided: "Voided by Monaco"
        case .open: "Voting open"
        }
    }

    public static func seal(status: ProposalStatus) -> Seal {
        if passes(status) { return .passed }
        return status == .failed ? .failed : .neutral
    }

    public static func tallyLine(tally: ProposalTally) -> String {
        "✓ \(tally.yes) · \(tally.yes + tally.no) of \(tally.voters) voted · \(tally.no) ✕"
    }

    public static func units(atomics: Decimal, decimals: Int) -> String? {
        guard atomics >= 0, (0...18).contains(decimals) else { return nil }
        let hundredths = TokenAmount.rounded(atomics / TokenAmount.scale(decimals - 2), .plain)
        let whole = TokenAmount.rounded(hundredths / 100, .down)
        guard let cents = TokenAmount.int64(hundredths - whole * 100) else { return nil }
        let text = TokenAmount.text(whole)
        if cents == 0 { return text }
        if cents % 10 == 0 { return "\(text).\(cents / 10)" }
        return cents < 10 ? "\(text).0\(cents)" : "\(text).\(cents)"
    }

    public static func unitName(kind: AssetKind) -> String { kind == .preIpo ? "tokens" : "sh" }

    public static func pendingUnits(atomics: Decimal, decimals: Int, exact: Bool, kind: AssetKind) -> String? {
        units(atomics: atomics, decimals: decimals).map { "\(exact ? "" : "≈ ")\($0) \(unitName(kind: kind))" }
    }

    static func isFilled(_ swap: ProposalSwap?) -> Bool {
        guard let swap else { return false }
        return swap.status == "confirmed" && swap.filledAt != nil && swap.priceMicros != nil
            && swap.tokenAmount != nil && swap.tokenDecimals != nil
    }

    public static func filled(_ fill: ProposalSwap, unit: FillUnit, isSell: Bool = false) -> String? {
        guard isFilled(fill), let price = fill.priceMicros, let amount = fill.tokenAmount,
            let decimals = fill.tokenDecimals, let count = units(atomics: amount, decimals: decimals)
        else { return nil }
        let name: String
        switch unit {
        case .shares: name = "sh"
        case .tokens: name = "tokens"
        case .ticker(let symbol): name = symbol
        }
        return "\(isSell ? "Sold" : "Bought") \(count) \(name) at \(UsdAmountFormatter.format(micros: price))"
    }

    public static func filledShares(_ fill: ProposalSwap?) -> String? {
        guard isFilled(fill), let amount = fill?.tokenAmount, let decimals = fill?.tokenDecimals else { return nil }
        return units(atomics: amount, decimals: decimals).map { "\($0) \($0 == "1" ? "share" : "shares")" }
    }

    public static func momentTitle(symbol: String, assetKind: AssetKind, isSell: Bool) -> String {
        "You \(isSell ? "sold" : "own") \(AssetSymbolFormatter.display(symbol, kind: assetKind))"
    }

    public static func momentTrade(_ fill: ProposalSwap?) -> String? {
        guard isFilled(fill), let price = fill?.priceMicros, let amount = fill?.usdcMicros else { return nil }
        return "\(ShareProposalText.wholeDollars(amount)) at \(UsdAmountFormatter.format(micros: price))"
    }

    public static func momentVotes(yes: Int) -> String { "\(yes) of you said yes." }

    public static func caption(
        status: ProposalStatus, tally: ProposalTally, swap: ProposalSwap?, isSell: Bool, pendingUnits: String?,
        statusMessage: String?, calendar: Calendar = .current, isRule: Bool = false
    ) -> String? {
        if isRule { return ProposalRuleCopy.caption(status: status, tally: tally) }
        if let swap, isFilled(swap), let price = swap.priceMicros, let at = swap.filledAt {
            return "filled at \(UsdAmountFormatter.format(micros: price)) · \(day(at, calendar: calendar))"
        }
        switch status {
        case .passed, .executed:
            let verb = isSell ? "selling" : "buying"
            return pendingUnits.map { "\(verb) \($0) · in progress" } ?? "in progress"
        case .failed: return "needed \(tally.needed) · no trade"
        case .expired: return "closed before \(tally.needed) yes · no trade"
        case .executionBlocked: return statusMessage
        case .withdrawn, .voided, .open: return nil
        }
    }

    public static func tradeRow(
        swap: ProposalSwap, isSell: Bool, sinceBps: Int64?, calendar: Calendar = .current,
        assetKind: AssetKind = .stock
    ) -> TradeRow? {
        guard let title = filled(swap, unit: assetKind == .preIpo ? .tokens : .shares, isSell: isSell),
            let at = swap.filledAt
        else { return nil }
        var subtitle = "Filled \(clock(at, calendar: calendar))"
        if let fee = swap.feeMicros { subtitle += " · fee \(UsdAmountFormatter.format(micros: fee))" }
        return TradeRow(
            title: title, subtitle: subtitle, trailing: sinceBps.map(percent), tone: tone(sinceBps))
    }

    public static func drawsTradeRow(status: ProposalStatus, isRule: Bool = false) -> Bool {
        if isRule { return false }
        return switch status {
        case .passed, .executed, .executionBlocked: true
        case .open, .failed, .expired, .withdrawn, .voided: false
        }
    }

    public static func pendingTradeRow(swap: ProposalSwap?, isSell: Bool, units: String?, statusMessage: String?)
        -> Row
    {
        let verb = isSell ? "Selling" : "Buying"
        let title = units.map { "\(verb) \($0)" } ?? verb
        if swap?.status == "failed" {
            return Row(title: title, subtitle: swap?.failureMessage ?? "The trade did not go through.")
        }
        if let statusMessage, swap == nil { return Row(title: title, subtitle: statusMessage) }
        return Row(title: title, subtitle: "In progress")
    }

    public static func myRow(myVote: ProposalMyVote?, choice: ProposalBallot?, status: ProposalStatus) -> Row? {
        guard let choice else { return nil }
        let title = "You voted \(choice.label)"
        guard let myVote else { return Row(title: title, subtitle: nil) }
        if myVote.decided, passes(status) {
            return Row(title: title, subtitle: "The \(ProposalVoteCopy.ordinal(myVote.yesOrder)) yes · it passed")
        }
        if myVote.decided, status == .failed {
            return Row(title: title, subtitle: "The \(ProposalVoteCopy.ordinal(myVote.noOrder)) no · it failed")
        }
        return Row(title: title, subtitle: "\(ProposalVoteCopy.ordinal(myVote.order)) of \(myVote.of)")
    }

    public static func notVotedRow(names: [String], status: ProposalStatus) -> String? {
        guard status == .failed || status == .expired, let first = names.first else { return nil }
        switch names.count {
        case 1: return "\(first) did not vote"
        case 2: return "\(first) and \(names[1]) did not vote"
        default: return "\(first), \(names[1]) and \(names.count - 2) more did not vote"
        }
    }

    public static func action(status: ProposalStatus, canPropose: Bool, isRule: Bool = false) -> Action? {
        if passes(status) && status != .executionBlocked { return .share }
        if (status == .failed || status == .expired) && canPropose && !isRule { return .proposeAgain }
        return nil
    }

    private static func tone(_ bps: Int64?) -> ProposalStats.Tone {
        guard let bps else { return .plain }
        return bps > 0 ? .gain : bps < 0 ? .loss : .plain
    }

    private static func percent(_ bps: Int64) -> String {
        let sign = bps > 0 ? "+" : bps < 0 ? "−" : ""
        let tenths = (bps.magnitude + 5) / 10
        let body = tenths % 10 == 0 ? "\(tenths / 10)" : "\(tenths / 10).\(tenths % 10)"
        return "\(sign)\(body)%"
    }

    private static func clock(_ date: Date, calendar: Calendar) -> String {
        SharedFormatters.string(from: date, pattern: .fixed("h:mm a"), locale: posix, calendar: calendar)
    }

    private static func day(_ date: Date, calendar: Calendar) -> String {
        SharedFormatters.string(from: date, pattern: .fixed("MMM d"), locale: posix, calendar: calendar)
    }
}
