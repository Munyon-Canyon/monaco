import Foundation
import MonacoAPI

public enum CabalMemberGroup: Equatable, Sendable {
    case admin
    case voter
    case member

    public init(_ row: Components.Schemas.CabalMemberRow) {
        switch (row.role, row.canVote) {
        case (.creator, _), (.admin, _): self = .admin
        case (_, true): self = .voter
        default: self = .member
        }
    }

    public var word: String {
        switch self {
        case .admin: "Admin"
        case .voter: "Voter"
        case .member: "Member"
        }
    }

    public var votes: Bool { self != .member }
}

public enum CabalMemberCopy {
    public static let invite = "Invite to this cabal"
    public static let approve = "Approve"
    public static let decline = "Decline"
    public static let declinedToast = "Declined."

    public static func name(_ row: Components.Schemas.CabalMemberRow, viewerID: String?) -> String {
        let shown = row.displayName.isEmpty ? (row.handle.map { "@\($0)" } ?? "Someone") : row.displayName
        return row.userId == viewerID ? "You" : shown
    }

    public static func roleWord(_ row: Components.Schemas.CabalMemberRow) -> String? {
        switch row.role {
        case .creator: "Creator"
        case .admin: "Admin"
        case .member: nil
        }
    }

    public static func share(basisPoints: Int32) -> String {
        if basisPoints > 0 && basisPoints < 100 { return "<1%" }
        return "\(basisPoints / 100)%"
    }

    public static func requestLine(via: String?, createdAt: Date, now: Date) -> String {
        let age = ProposalCardCopy.age(since: createdAt, now: now)
        guard let via else { return "Asked to join \u{00B7} \(age)" }
        return "Asked to join \u{00B7} \(via)'s link \u{00B7} \(age)"
    }

    public static func seeAll(_ count: Int32) -> String { "View all \(FollowCountFormatter.count(Int(count)))" }

    public static func joinedToast(name: String, cabal: String) -> String { "\(name) joined \(cabal)." }

    public static func voterAction(_ group: CabalMemberGroup) -> String {
        group.votes ? "Propose removing as voter" : "Propose making a voter"
    }

    public static let passCreatorAction = "Pass the creator role"

    public static func adminAction(_ group: CabalMemberGroup) -> String {
        group == .admin ? "Propose removing as admin" : "Propose making an admin"
    }
}
