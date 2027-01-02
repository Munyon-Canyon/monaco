import Foundation
import MonacoAPI
import XCTest

@testable import MonacoCore

final class CabalMemberCopyTests: XCTestCase {
    private func row(
        _ role: Components.Schemas.CabalMemberRow.RolePayload, canVote: Bool = true, name: String = "Kai",
        handle: String? = "kai", month: [Int32] = [7, 9, 11, 11]
    ) -> Components.Schemas.CabalMemberRow {
        .init(
            userId: "u1", handle: handle, displayName: name, photoUrl: nil, role: role, canVote: canVote,
            joinedAt: Date(timeIntervalSince1970: 1_790_000_000), ownershipBps: 3500,
            month: .init(right: month[0], resolved: month[1], voted: month[2], eligible: month[3]), crown: false)
    }

    func testTheViewerReadsAsYou() {
        XCTAssertEqual(CabalMemberCopy.name(row(.admin, name: "Andres"), viewerID: "u1"), "You")
        XCTAssertEqual(CabalMemberCopy.name(row(.admin, name: "Andres"), viewerID: "u2"), "Andres")
        XCTAssertEqual(CabalMemberCopy.name(row(.admin, name: "Andres"), viewerID: nil), "Andres")
    }

    func testANamelessMemberShowsTheHandleOrSomeone() {
        XCTAssertEqual(CabalMemberCopy.name(row(.member, name: ""), viewerID: nil), "@kai")
        XCTAssertEqual(CabalMemberCopy.name(row(.member, name: "", handle: nil), viewerID: nil), "Someone")
    }

    func testTheShareRoundsDownAndUnderOnePercentReadsLessThanOne() {
        XCTAssertEqual(CabalMemberCopy.share(basisPoints: 3500), "35%")
        XCTAssertEqual(CabalMemberCopy.share(basisPoints: 1299), "12%")
        XCTAssertEqual(CabalMemberCopy.share(basisPoints: 99), "<1%")
        XCTAssertEqual(CabalMemberCopy.share(basisPoints: 1), "<1%")
        XCTAssertEqual(CabalMemberCopy.share(basisPoints: 0), "0%")
        XCTAssertEqual(CabalMemberCopy.share(basisPoints: 10000), "100%")
    }

    func testTheRequestLineNamesTheLinkWhenThereIsOne() {
        let created = Date(timeIntervalSince1970: 1_790_000_000)
        let now = created.addingTimeInterval(2 * 3600 + 30)
        XCTAssertEqual(
            CabalMemberCopy.requestLine(via: "Jordan", createdAt: created, now: now),
            "Asked to join \u{00B7} Jordan's link \u{00B7} 2h")
        XCTAssertEqual(
            CabalMemberCopy.requestLine(via: nil, createdAt: created, now: now), "Asked to join \u{00B7} 2h")
    }

    func testTheProposeActionsFollowTheCurrentRole() {
        XCTAssertEqual(CabalMemberCopy.voterAction(.member), "Propose making a voter")
        XCTAssertEqual(CabalMemberCopy.voterAction(.voter), "Propose removing as voter")
        XCTAssertEqual(CabalMemberCopy.adminAction(.voter), "Propose making an admin")
        XCTAssertEqual(CabalMemberCopy.adminAction(.admin), "Propose removing as admin")
        XCTAssertEqual(CabalMemberCopy.passCreatorAction, "Pass the creator role")
    }

    func testTheSmallStringsRead() {
        XCTAssertEqual(CabalMemberCopy.seeAll(8), "View all 8")
        XCTAssertEqual(CabalMemberCopy.joinedToast(name: "Leo", cabal: "AC Capital"), "Leo joined AC Capital.")
    }
}
