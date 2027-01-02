import Foundation
import Observation

public enum CabalTab: String, CaseIterable, Hashable, Sendable {
    case portfolio
    case chat
    case about

    public static let `default`: CabalTab = .portfolio

    public static func shown(isReadOnly: Bool) -> [CabalTab] {
        isReadOnly ? [.portfolio, .about] : allCases
    }

    public func resolved(isReadOnly: Bool) -> CabalTab {
        Self.shown(isReadOnly: isReadOnly).contains(self) ? self : .default
    }

    public var title: String { rawValue.capitalized }
}

@Observable
@MainActor
public final class CabalTabSelection {
    public var tab: CabalTab

    public init(_ tab: CabalTab = .default) {
        self.tab = tab
    }
}
