import Foundation

public enum OfflineCopy {
    public static let title = "You’re offline"
    public static let retry = "Try again"
    public static let stillOffline = "Still offline"

    public static func detail(loadedAt: Date?, now: Date) -> String {
        guard let loadedAt else { return "Check your connection" }
        let minutes = Int(now.timeIntervalSince(loadedAt) / 60)
        if minutes < 1 { return "Showing the latest we have" }
        if minutes < 60 { return "Showing \(ago(minutes, "minute"))" }
        if minutes < 1_440 { return "Showing \(ago(minutes / 60, "hour"))" }
        return "Showing \(ago(minutes / 1_440, "day"))"
    }

    private static func ago(_ count: Int, _ unit: String) -> String {
        "\(count) \(unit)\(count == 1 ? "" : "s") ago"
    }
}
