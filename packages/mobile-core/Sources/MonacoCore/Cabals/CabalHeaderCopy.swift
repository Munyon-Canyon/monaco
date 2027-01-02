import Foundation

public enum CabalHeaderCopy {
    public static func compactDollars(_ micros: Int64) -> String {
        let text = UsdAmountFormatter.format(micros: micros)
        return text.hasSuffix(".00") ? String(text.dropLast(3)) : text
    }

    public static func shortName(_ name: String) -> String {
        var words = name.split(separator: " ")
        while words.count > 1, let last = words.last, companySuffixes.contains(last.lowercased()) {
            words.removeLast()
        }
        return words.joined(separator: " ")
    }

    private static let companySuffixes: Set<String> = [
        "management", "partners", "group", "holdings", "llc", "inc", "co",
    ]

    public static func wholeDollars(_ micros: Int64) -> String {
        let text = UsdAmountFormatter.format(micros: max(micros, 0) / 1_000_000 * 1_000_000)
        return text.hasSuffix(".00") ? String(text.dropLast(3)) : text
    }

    public static func percent(basisPoints: Int) -> String {
        if basisPoints > 0, basisPoints < 100 { return "<1%" }
        return "\((max(basisPoints, 0) + 50) / 100)%"
    }

    public struct TreasuryChange: Equatable, Sendable {
        public let text: String
        public let direction: PortfolioSummary.Direction
    }

    public static func treasuryChange(_ curve: ValueCurve?) -> TreasuryChange? {
        guard let points = curve?.drawnNavPoints, let first = points.first?.value, first > 0,
            let last = points.last?.value
        else { return nil }
        let delta = last - first
        let scaled = delta * 10_000
        let half = first / 2
        let basisPoints = (scaled >= 0 ? scaled + half : scaled - half) / first
        let direction = PortfolioSummary.Direction(signedMicros: delta)
        guard let pnl = curve?.change(.pnl), pnl.direction == direction, let amount = pnl.amountText else {
            return TreasuryChange(
                text: PercentFormatter.format(basisPoints: basisPoints, signed: true, fractionDigits: 1),
                direction: direction)
        }
        let percent = PercentFormatter.format(basisPoints: abs(basisPoints), signed: false, fractionDigits: 1)
        return TreasuryChange(text: "\(amount) \u{00B7} \(percent)", direction: direction)
    }
}
