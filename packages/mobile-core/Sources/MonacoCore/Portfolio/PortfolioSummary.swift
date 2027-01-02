import Foundation
import MonacoAPI

public struct PortfolioSummary: Equatable, Sendable {
    public enum Direction: Equatable, Sendable {
        case up
        case down
        case flat

        init(signedMicros: Int64) {
            self = signedMicros > 0 ? .up : (signedMicros < 0 ? .down : .flat)
        }

        public init(pnlMicros: Int64) {
            let halfCent: UInt64 = 5_000
            self = pnlMicros.magnitude < halfCent ? .flat : Direction(signedMicros: pnlMicros)
        }

        var arrow: String {
            switch self {
            case .up: "▲ "
            case .down: "▼ "
            case .flat: ""
            }
        }
    }

    public struct Row: Equatable, Sendable, Identifiable {
        public let id: String
        public let name: String
        public let pictureURL: String?
        public let valueMicros: Int64
        public let value: String
        public let arrivingMicros: Int64
        public let isStale: Bool
        public let valuedAt: Date?
        public let pnlMicros: Int64
        public let pnl: String
        public let returnText: String
        public let returnBps: Int64?
        public let slice: String
        public let share: String?
        public let memberCount: Int
        public let ownershipBps: Int64
        public let direction: Direction

        init(_ cabal: Components.Schemas.PortfolioCabal, cabalCount: Int) {
            id = cabal.cabal.id
            name = cabal.cabal.name
            pictureURL = cabal.cabal.pictureUrl
            valueMicros = cabal.valueMicros
            value = UsdAmountFormatter.format(flooredMicros: cabal.valueMicros)
            arrivingMicros = cabal.arrivingMicros ?? 0
            isStale = cabal.stale ?? false
            valuedAt = cabal.valuedAt
            pnlMicros = cabal.pnlMicros
            pnl = UsdAmountFormatter.format(signedMicros: cabal.pnlMicros)
            returnText = PortfolioSummary.percent(cabal.returnBps)
            returnBps = cabal.returnBps
            slice = PercentFormatter.format(basisPoints: cabal.sliceBps, signed: false)
            share =
                cabalCount > 1
                ? "\(PercentFormatter.format(basisPoints: cabal.sliceBps, signed: false, fractionDigits: 0)) of your cabals"
                : nil
            memberCount = Int(cabal.memberCount)
            ownershipBps = Int64(cabal.ownershipBps)
            direction = Direction(pnlMicros: cabal.pnlMicros)
        }
    }

    public let totalMicros: Int64
    public let arrivingMicros: Int64
    public let netWorth: Int64
    public let cash: Int64
    public let total: String
    public let pnl: String
    public let returnText: String
    public let chip: String
    public let direction: Direction
    public let rows: [Row]
    public let stats: ProfileStats

    public var isEmpty: Bool { rows.isEmpty }

    public var hasStaleCabal: Bool { rows.contains { $0.isStale } }

    public func netWorthMicros(cashMicros: Int64) -> Int64 {
        max(0, totalMicros + arrivingMicros + cashMicros)
    }

    public init(_ portfolio: Components.Schemas.MyPortfolio) {
        rows = portfolio.cabals.map { Row($0, cabalCount: portfolio.cabals.count) }
        stats = ProfileStats(portfolio)
        totalMicros = portfolio.totalValueMicros
        arrivingMicros = portfolio.arrivingMicros ?? 0
        netWorth = portfolio.netWorthMicros
        cash = portfolio.cashMicros
        total = UsdAmountFormatter.format(flooredMicros: portfolio.totalValueMicros)
        pnl = UsdAmountFormatter.format(signedMicros: portfolio.pnlMicros)
        returnText = Self.percent(portfolio.returnBps)
        direction = Direction(pnlMicros: portfolio.pnlMicros)
        if portfolio.cabals.isEmpty {
            chip = UsdAmountFormatter.format(micros: 0)
        } else {
            let gain = UsdAmountFormatter.format(micros: Int64(clamping: portfolio.pnlMicros.magnitude))
            let percent = Self.percent(portfolio.returnBps.map { Int64(clamping: $0.magnitude) }, signed: false)
            chip = "\(direction.arrow)\(gain) · \(percent)"
        }
    }

    static func percent(_ basisPoints: Int64?, signed: Bool = true) -> String {
        guard let basisPoints else { return "—" }
        return PercentFormatter.format(basisPoints: basisPoints, signed: signed, fractionDigits: 1)
    }
}
