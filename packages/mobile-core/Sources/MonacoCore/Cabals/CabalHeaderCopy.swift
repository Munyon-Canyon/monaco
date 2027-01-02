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
}
