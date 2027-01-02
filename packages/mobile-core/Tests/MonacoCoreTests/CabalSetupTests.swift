import Foundation
import MonacoAPI
import MonacoCore
import MonacoTestSupport
import XCTest

@MainActor
final class CabalSetupTests: XCTestCase {
    private static let cabalID = "cabal-1"
    private static let closedPath = "/v1/cabals/cabal-1/proposals?filter=closed&limit=1"

    func testAFreshCabalStartsByInvitingFriends() {
        let setup = CabalSetup(cabal: cabal(members: 1), hasClosedProposal: false, potState: .zero)
        XCTAssertEqual(setup?.done, [.start])
        XCTAssertEqual(setup?.current, .invite)
        XCTAssertEqual(setup?.isAlone, true)
        XCTAssertEqual(setup?.hasMoney, false)
    }

    func testFriendsThenMoneyMoveTheStepOn() {
        XCTAssertEqual(
            CabalSetup(cabal: cabal(), hasClosedProposal: false, potState: .zero)?.current, .fund)
        XCTAssertEqual(
            CabalSetup(cabal: cabal(), hasClosedProposal: false, potState: .cashOnly)?.current, .propose)
    }

    func testMoneyBeforeFriendsKeepsInvitingCurrentAndMoneyDone() {
        let setup = CabalSetup(cabal: cabal(members: 1), hasClosedProposal: false, potState: .cashOnly)
        XCTAssertEqual(setup?.current, .invite)
        XCTAssertEqual(setup?.hasMoney, true)
    }

    func testAnyProposalEndsTheSetup() {
        XCTAssertNil(CabalSetup(cabal: cabal(), hasClosedProposal: true, potState: .cashOnly))
        XCTAssertNil(CabalSetup(cabal: cabal(open: 1), hasClosedProposal: false, potState: .cashOnly))
    }

    func testNothingShowsBeforeTheReadsLandOrToAnOutsiderOrInAClosedCabal() {
        XCTAssertNil(CabalSetup(cabal: nil, hasClosedProposal: false, potState: .zero))
        XCTAssertNil(CabalSetup(cabal: cabal(), hasClosedProposal: nil, potState: .zero))
        XCTAssertNil(CabalSetup(cabal: cabal(), hasClosedProposal: false, potState: nil))
        XCTAssertNil(CabalSetup(cabal: .sample(role: nil), hasClosedProposal: false, potState: .zero))
        var closed = cabal()
        closed.status = CabalClosedModel.closedStatus
        XCTAssertNil(CabalSetup(cabal: closed, hasClosedProposal: false, potState: .zero))
    }

    func testTheModelReadsOneClosedProposalAndFollowsTheAnswer() async throws {
        let none = try Self.page([])
        let one = try Self.page([.sample(status: .executed)])
        let (model, transport, _) = make([
            .json(.ok, none), .json(.ok, one), .failure(URLError(.notConnectedToInternet)),
        ])

        XCTAssertNil(model.hasClosedProposal)
        XCTAssertFalse(model.isSettled)
        await model.load()
        XCTAssertTrue(model.isSettled)
        XCTAssertEqual(model.hasClosedProposal, false)
        await model.load()
        XCTAssertEqual(model.hasClosedProposal, true)
        await model.load()
        XCTAssertEqual(model.hasClosedProposal, true)
        let paths = await transport.sent.compactMap(\.path)
        XCTAssertEqual(paths, Array(repeating: Self.closedPath, count: 3))
    }

    func testAHintReloadsTheClosedRead() async throws {
        let (model, _, hints) = make([.json(.ok, try Self.page([.sample(status: .executed)]))])
        model.setVisible(true)
        let observer = Task { await model.observe() }
        await hints.waitForSubscribers(1)

        await hints.send(.changed(.cabal(Self.cabalID), what: "proposals", id: "1"))

        for _ in 0..<2000 where model.hasClosedProposal != true {
            await Task.yield()
        }
        XCTAssertEqual(model.hasClosedProposal, true)
        observer.cancel()
    }

    private func cabal(open: Int32 = 0, members: Int32 = 3) -> Components.Schemas.Cabal {
        var cabal = Components.Schemas.Cabal.sample(role: "member")
        cabal.openProposalCount = open
        cabal.memberCount = members
        return cabal
    }

    private func make(_ replies: [StubTransport.Reply]) -> (CabalEmptyModel, StubTransport, FakeHintStream) {
        let transport = StubTransport(routes: [Self.closedPath: replies])
        let hints = FakeHintStream()
        let model = CabalEmptyModel(
            cabalID: Self.cabalID,
            api: APIClient(serverURL: testServerURL, tokens: StubTokenProvider(token: "token-1"), transport: transport),
            hints: hints)
        return (model, transport, hints)
    }

    private static func page(_ proposals: [Components.Schemas.Proposal]) throws -> String {
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        return String(
            decoding: try encoder.encode(Components.Schemas.ProposalList(proposals: proposals, nextCursor: nil)),
            as: UTF8.self)
    }
}
