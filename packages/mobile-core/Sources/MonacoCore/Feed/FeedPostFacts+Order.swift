import Foundation
import MonacoAPI

extension FeedPostFacts {
    struct Order {
        let trade: Trade
        let sentences: [String]

        init?(_ item: Components.Schemas.FeedItem, kind: FeedPostKind, now: Date) {
            guard let symbol = FeedPostFacts.text(item.symbol), let action = item.action.map(Action.init) else {
                return nil
            }
            let state: State
            switch kind {
            case .proposal: state = .asking(item, now: now)
            case .reply: state = .plain("In reply to this proposal")
            case .trade: state = .filled(item, isSell: action == .sell)
            case .result: state = .result(item, isSell: action == .sell)
            case .threshold, .memberJoined, .cabalCreated, .other: return nil
            }
            let isPreIPO = item.assetKind == .preIpo
            let ticker =
                isPreIPO
                ? FeedPostFacts.text(item.assetName) ?? AssetSymbolFormatter.display(symbol, kind: .preIpo)
                : AssetSymbolFormatter.display(symbol)
            let title = "\(action.verb(isDone: state.isFilled)) \(ticker)"
            let amount = Self.amount(of: item, isFilled: state.isFilled)
            let returnBps = state.isFilled && !isPreIPO ? item.returnBps : nil
            let note = [isPreIPO ? "Pre-IPO" : nil, state.note].compactMap { $0 }.joined(separator: " \u{00B7} ")
            trade = Trade(
                symbol: symbol, logoURL: FeedPostFacts.text(item.assetLogoUrl), isPreIPO: isPreIPO, assetName: ticker,
                title: title, note: note, isWarning: state.isWarning, amount: amount?.short,
                returnBps: returnBps, chart: isPreIPO ? [] : Self.chart(of: item))
            let head = [title, amount?.spoken, returnBps.map(Self.spokenMove)].compactMap { $0 }
            sentences = [head.joined(separator: ", "), isPreIPO ? "Pre-IPO" : nil, state.note]
                .compactMap { $0 }.map { $0 + "." }
        }

        private static func amount(
            of item: Components.Schemas.FeedItem, isFilled: Bool
        ) -> (short: String, spoken: String)? {
            if let micros = (isFilled ? item.filledUsdcMicros : nil) ?? item.usdcMicros {
                let formatted = UsdAmountFormatter.format(micros: micros)
                return (
                    formatted.hasSuffix(".00") ? String(formatted.dropLast(3)) : formatted, spokenDollars(micros)
                )
            }
            guard let units = item.tokenAmountValue, let decimals = item.tokenDecimals, units > 0,
                let quantity = TokenQuantityFormatter.quantity(atomics: units, decimals: decimals)
            else { return nil }
            let label = TokenQuantityFormatter.label(
                quantity: quantity, kind: item.assetKind == .preIpo ? .preIpo : .stock)
            return (label, label)
        }

        private static func spokenDollars(_ micros: Int64) -> String {
            let cents = (micros + 5_000) / 10_000
            let (dollars, remainder) = (cents / 100, cents % 100)
            guard remainder == 0 else { return "\(dollars).\(remainder < 10 ? "0" : "")\(remainder) dollars" }
            return "\(dollars) \(dollars == 1 ? "dollar" : "dollars")"
        }

        private static func spokenMove(_ bps: Int64) -> String {
            let number = PercentFormatter.format(
                basisPoints: Int64(clamping: bps.magnitude), signed: false, fractionDigits: 1
            ).dropLast()
            return bps == 0 ? "unchanged" : "\(bps < 0 ? "down" : "up") \(number) percent"
        }

        private static func chart(of item: Components.Schemas.FeedItem) -> [CurvePoint] {
            let points = (item.chart?.points ?? []).map { CurvePoint(at: $0.at, value: $0.priceMicros) }
            return points.count < 2 ? [] : points
        }
    }

    private enum Action: Equatable {
        case buy, sell
        case other(String)

        init(_ raw: String) {
            switch raw {
            case "buy": self = .buy
            case "sell": self = .sell
            default: self = .other(raw)
            }
        }

        func verb(isDone: Bool) -> String {
            switch self {
            case .buy: isDone ? "Bought" : "Buy"
            case .sell: isDone ? "Sold" : "Sell"
            case .other(let raw): FeedPostFacts.capitalized(raw)
            }
        }
    }

    private struct State {
        let note: String
        var isWarning = false
        var isFilled = false

        static func plain(_ note: String, isWarning: Bool = false) -> State {
            State(note: note, isWarning: isWarning)
        }

        static func asking(_ item: Components.Schemas.FeedItem, now: Date) -> State {
            switch item.status {
            case "passed", "executed", "execution_failed", "execution_blocked": return .plain("Passed")
            case "failed", "expired": return .plain("Didn\u{2019}t pass")
            case "withdrawn": return .plain("Withdrawn")
            case "voided": return .plain("Voided")
            default: break
            }
            guard let expiresAt = item.expiresAt else { return .plain("Voting open") }
            guard expiresAt > now else { return .plain("Voting closed") }
            return .plain(ProposalVoteCopy.timeLeft(until: expiresAt, now: now) + " to vote")
        }

        static func result(_ item: Components.Schemas.FeedItem, isSell: Bool) -> State {
            guard item.outcome == .passed else { return .plain("Didn\u{2019}t pass") }
            switch item.fillState {
            case .filled: return .filled(item, isSell: isSell)
            case .partial: return .plain("Half filled", isWarning: true)
            case .failed: return .plain("Didn\u{2019}t go through", isWarning: true)
            default: return .plain(isSell ? "Selling now" : "Buying now")
            }
        }

        static func filled(_ item: Components.Schemas.FeedItem, isSell: Bool) -> State {
            var state = State.plain((isSell ? held(item) : nil) ?? "Filled")
            state.isFilled = true
            return state
        }

        private static func held(_ item: Components.Schemas.FeedItem) -> String? {
            guard let markers = item.chart?.markers, let buy = markers.first(where: { $0.side == .buy }),
                let sell = markers.last(where: { $0.side == .sell }), sell.at > buy.at
            else { return nil }
            let days = Int(sell.at.timeIntervalSince(buy.at) / 86_400)
            switch days {
            case ..<1: return "Held under a day"
            case ..<14: return "Held \(days) \(days == 1 ? "day" : "days")"
            case ..<60: return "Held \(days / 7) weeks"
            default: return "Held \(days / 30) months"
            }
        }
    }
}
