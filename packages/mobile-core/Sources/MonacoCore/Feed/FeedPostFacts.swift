import Foundation
import MonacoAPI

public struct FeedPostFacts: Equatable, Sendable {
    public enum Lead: Equatable, Sendable {
        case person(name: String, photoURL: String?, userID: String)
        case cabal(name: String, pictureURL: String?, cabalID: String?)
    }

    public struct Trade: Equatable, Sendable {
        public let symbol: String
        public let logoURL: String?
        public let isPreIPO: Bool
        public let assetName: String
        public let title: String
        public let note: String
        public let isWarning: Bool
        public let amount: String?
        public let returnBps: Int64?
        public let chart: [CurvePoint]
    }

    public let lead: Lead
    public let name: String
    public let cabalName: String?
    public let age: String
    public let words: String?
    public let trade: Trade?
    public let companyName: String?
    public let spoken: String

    public var place: String {
        [cabalName, age].compactMap { $0 }.joined(separator: " \u{00B7} ")
    }

    public init(_ item: Components.Schemas.FeedItem, now: Date) {
        let kind = FeedPostKind(item.kind)
        let age = Age(item.createdAt, now: now)
        let cabal = Self.text(item.cabalName)
        let order = Order(item, kind: kind, now: now)
        let words = Self.words(of: item, kind: kind, hasTrade: order != nil)
        if let actorID = item.actorId {
            name = Self.text(item.actorName) ?? "Someone"
            lead = .person(name: name, photoURL: Self.text(item.actorPhotoUrl), userID: actorID)
            cabalName = [.memberJoined, .cabalCreated].contains(kind) ? nil : cabal
        } else {
            name = cabal ?? "Monaco"
            lead = .cabal(name: name, pictureURL: Self.text(item.cabalPictureUrl), cabalID: item.cabalId)
            cabalName = nil
        }
        self.age = age.short
        self.words = words
        trade = order?.trade
        companyName = Self.text(item.assetName)
        let head = [name, cabalName, age.spoken].compactMap { $0 }.joined(separator: ", ")
        spoken = ([head, words].compactMap { $0 }.map(Self.sentence) + (order?.sentences ?? [])).joined(separator: " ")
    }
}

extension FeedPostFacts {
    private struct Age {
        let short: String
        let spoken: String

        init(_ date: Date, now: Date) {
            let elapsed = Int(now.timeIntervalSince(date))
            switch elapsed {
            case ..<60: (short, spoken) = ("now", "just now")
            case ..<3600: (short, spoken) = Self.unit(elapsed / 60, "m", "minute")
            case ..<86_400: (short, spoken) = Self.unit(elapsed / 3600, "h", "hour")
            case ..<(7 * 86_400): (short, spoken) = Self.unit(elapsed / 86_400, "d", "day")
            default:
                let label = RelativeTimeFormatter.label(date: date, now: now)
                (short, spoken) = (label, "on \(label)")
            }
        }

        private static func unit(_ count: Int, _ short: String, _ word: String) -> (String, String) {
            ("\(count)\(short)", "\(count) \(word)\(count == 1 ? "" : "s") ago")
        }
    }

    static func text(_ raw: String?) -> String? {
        guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !trimmed.isEmpty else { return nil }
        return trimmed
    }

    private static func sentence(_ text: String) -> String {
        text.last.map { ".!?\u{2026}".contains($0) } == true ? text : text + "."
    }

    private static func words(
        of item: Components.Schemas.FeedItem, kind: FeedPostKind, hasTrade: Bool
    ) -> String? {
        switch kind {
        case .memberJoined: "Joined \(text(item.cabalName) ?? "a cabal")"
        case .cabalCreated: "Started \(text(item.cabalName) ?? "a cabal")"
        case .proposal, .reply, .result, .trade, .threshold, .other:
            text(item.body) ?? (hasTrade ? nil : text(item.title))
        }
    }

    static func capitalized(_ word: String) -> String {
        word.prefix(1).uppercased() + word.dropFirst()
    }
}
