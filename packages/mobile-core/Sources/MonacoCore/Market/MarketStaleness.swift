import Foundation

public enum MarketStaleness {
    public static let priceAgeLimit: TimeInterval = 5 * 60

    public static func isDelayed(
        serverStale: Bool?, priceAsOf: Date?, session: MarketSession, now: Date
    ) -> Bool {
        if serverStale == true { return true }
        guard session == .open, let priceAsOf else { return false }
        return now.timeIntervalSince(priceAsOf) > priceAgeLimit
    }
}
