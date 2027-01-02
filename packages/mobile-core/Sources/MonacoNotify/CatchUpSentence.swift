import Foundation
import MonacoAPI

public struct CatchUpSentence: Equatable, Sendable {
    public let name: String
    public let rest: String

    static let quoteLimit = 90

    public init(_ item: Components.Schemas.CatchUpItem) {
        if let done = Self.done(item) {
            name = "You"
            rest = done
            return
        }
        switch item.kind {
        case .waitingVote:
            name = Self.named(item.proposal?.proposer.name)
            rest = item.proposal.map(Self.wants) ?? "wants your vote."
        case .result:
            name = item.cabal?.name ?? "Your cabal"
            rest = item.proposal.map(Self.result) ?? "finished voting."
        case .reply:
            name = CatchUpCopy.personName(item)
            rest = Self.said("replied", item.comment?.body)
        case .mention:
            name = CatchUpCopy.personName(item)
            rest = Self.said("mentioned you", item.comment?.body ?? item.quote?.text)
        case .invite:
            name = CatchUpCopy.personName(item)
            rest = "invited you to \(item.cabal?.name ?? "a cabal")."
        }
    }

    private static func done(_ item: Components.Schemas.CatchUpItem) -> String? {
        switch item.clearedReason {
        case .voted where item.kind != .result:
            let isTrade = ["buy", "sell"].contains(item.proposal?.kind ?? "")
            let subject = item.proposal.map { isTrade ? CatchUpCopy.symbol($0) : "a rule change" } ?? "this"
            switch item.proposal?.yourChoice {
            case .yes: return "voted yes on \(subject)."
            case .no: return "voted no on \(subject)."
            case nil: return "voted on \(subject)."
            }
        case .replied: return "replied to \(CatchUpCopy.personName(item))."
        case .joined: return "joined \(item.cabal?.name ?? "a cabal")."
        case .voted, .cleared, nil: return nil
        }
    }

    private static func named(_ name: String?) -> String {
        guard let name, !name.isEmpty else { return "Someone" }
        return name
    }

    private static func wants(_ proposal: Components.Schemas.CatchUpProposal) -> String {
        switch proposal.kind {
        case "buy": "wants to buy \(CatchUpCopy.symbol(proposal))."
        case "sell": "wants to sell \(CatchUpCopy.symbol(proposal))."
        default: "wants to change the rules."
        }
    }

    private static func result(_ proposal: Components.Schemas.CatchUpProposal) -> String {
        let isTrade = ["buy", "sell"].contains(proposal.kind)
        let subject = isTrade ? CatchUpCopy.symbol(proposal) : "a rule change"
        switch proposal.outcome {
        case .filled where proposal.kind == "buy": return "bought \(subject)."
        case .filled where proposal.kind == "sell": return "sold \(subject)."
        case .filled: return "changed its rules."
        case .fillFailed: return "voted yes on \(subject), but it \(CatchUpCopy.fillFailedMarker)."
        case .failed: return "voted no on \(subject)."
        case .expired: return "ran out of time on \(subject)."
        case nil: return "finished voting on \(subject)."
        }
    }

    private static func said(_ verb: String, _ body: String?) -> String {
        let text = (body ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty else { return verb == "replied" ? "replied to you." : "\(verb)." }
        let quote = text.count > quoteLimit ? "\(text.prefix(quoteLimit))…" : text
        return "\(verb): “\(quote)”"
    }
}

public struct CatchUpGroup: Equatable, Sendable, Identifiable {
    public enum Period: String, Sendable {
        case today, week, earlier

        public var title: String {
            switch self {
            case .today: "Today"
            case .week: "This week"
            case .earlier: "Earlier"
            }
        }
    }

    public let period: Period
    public let items: [Components.Schemas.CatchUpItem]

    public var id: String { period.rawValue }
}

extension CatchUpScreen {
    public func groups(now: Date, calendar: Calendar) -> [CatchUpGroup] {
        let weekStart = calendar.date(byAdding: .day, value: -6, to: calendar.startOfDay(for: now)) ?? now
        let byPeriod = Dictionary(grouping: activeItems.sorted { $0.at > $1.at }) { item -> CatchUpGroup.Period in
            if item.at >= calendar.startOfDay(for: now) { return .today }
            return item.at >= weekStart ? .week : .earlier
        }
        return [CatchUpGroup.Period.today, .week, .earlier].compactMap { period in
            byPeriod[period].map { CatchUpGroup(period: period, items: $0) }
        }
    }
}

extension CatchUpCopy {
    public static func rowTime(_ at: Date, now: Date, calendar: Calendar) -> String {
        let startOfToday = calendar.startOfDay(for: now)
        let weekStart = calendar.date(byAdding: .day, value: -6, to: startOfToday) ?? now
        guard at < startOfToday, at >= weekStart else { return relativeTime(at, now: now, calendar: calendar) }
        return calendar.shortWeekdaySymbols[calendar.component(.weekday, from: at) - 1]
    }
}
