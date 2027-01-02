import Foundation
import MonacoAPI
import MonacoTestSupport
import XCTest

@testable import MonacoCore

@MainActor
final class CabalsTopModelTests: XCTestCase {
    private static let path = "/v1/leaderboards/cabals?range=1M&limit=5&sort=pnl"
    private static let ids = (1...3).map { "01890a5d-ac96-774b-bcce-b3020000000\($0)" }

    private static func rows() -> [Components.Schemas.LeaderboardRow] {
        [
            .sample(
                rank: 1, id: ids[0], name: "Long Game", kind: .cabal, pnlMicros: 6_240_000_000, returnBps: 1_820),
            .sample(rank: 2, id: ids[1], name: "Night Owls", kind: .cabal, pnlMicros: 390_500_000, returnBps: 1_240),
            .sample(rank: 3, id: ids[2], name: "Dip Buyers", kind: .cabal, pnlMicros: -4_560_000, returnBps: -96),
        ]
    }

    private static func encoded(_ value: some Encodable) throws -> StubTransport.Reply {
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        return .json(.ok, String(decoding: try encoder.encode(value), as: UTF8.self))
    }

    private static func reply(
        _ rows: [Components.Schemas.LeaderboardRow] = rows()
    ) throws -> StubTransport.Reply {
        var page = Components.Schemas.LeaderboardPage.samplePeople(count: 0)
        page.board = "cabals"
        page.rows = rows
        return try encoded(page)
    }

    private func make(
        _ replies: [StubTransport.Reply], cabals: StubTransport.Reply? = nil,
        hints: FakeHintStream = FakeHintStream()
    ) throws -> (CabalsTopModel, StubTransport) {
        let cabal = try cabals ?? Self.encoded(Components.Schemas.Cabal.sampleWithMembers(role: nil))
        var routes = [Self.path: replies]
        for id in Self.ids { routes["/v1/cabals/\(id)"] = Array(repeating: cabal, count: 4) }
        let transport = StubTransport(routes: routes)
        let api = APIClient(serverURL: testServerURL, tokens: StubTokenProvider(token: "token"), transport: transport)
        return (CabalsTopModel(api: api, hints: hints), transport)
    }

    private func getCount(_ transport: StubTransport) async -> Int {
        await transport.sent.filter { $0.path == Self.path }.count
    }

    private func waitUntil(_ predicate: @escaping () async -> Bool) async -> Bool {
        for _ in 0..<500 {
            if await predicate() { return true }
            await Task.yield()
        }
        return await predicate()
    }

    func testTheTopCabalsShowTheMonthsProfitWithTheirMembers() async throws {
        let (model, transport) = try make([try Self.reply()])
        XCTAssertEqual(model.phase, .loading)

        await model.load()

        guard case .ready(let tiles) = model.phase else { return XCTFail("not ready: \(model.phase)") }
        let sample = Components.Schemas.Cabal.sampleWithMembers(role: nil)
        XCTAssertEqual(tiles.map(\.name), ["Long Game", "Night Owls", "Dip Buyers"])
        XCTAssertEqual(tiles.map(\.pnlText), ["+$6,240", "+$391", "\u{2212}$4.56"])
        XCTAssertEqual(tiles.map(\.crowd?.memberCount), Array(repeating: sample.memberCount, count: 3))
        XCTAssertEqual(
            tiles[0].crowd?.faces.map(\.id), sample.members.prefix(CabalFace.shownOnCover).map(\.userId))
        let boardReads = await getCount(transport)
        XCTAssertEqual(boardReads, 1)
    }

    func testACabalThatCannotBeReadStillShowsItsFigures() async throws {
        let (model, _) = try make([try Self.reply()], cabals: .json(.internalServerError, "{}"))
        await model.load()
        guard case .ready(let tiles) = model.phase else { return XCTFail("not ready: \(model.phase)") }
        XCTAssertEqual(tiles.count, 3)
        XCTAssertEqual(tiles.compactMap(\.crowd), [])
    }

    func testARefreshReadsTheMembersAgain() async throws {
        let (model, transport) = try make([try Self.reply(), try Self.reply()])
        await model.load()
        await model.load()
        let cabalReads = await transport.sent.filter { $0.path?.hasPrefix("/v1/cabals/") == true }.count
        XCTAssertEqual(cabalReads, 6)
    }

    func testAnEmptyBoardHidesTheBlock() async throws {
        let (model, _) = try make([try Self.reply([])])
        await model.load()
        XCTAssertEqual(model.phase, .hidden)
    }

    func testAFailedFirstReadHidesTheBlock() async throws {
        let (model, _) = try make([.json(.internalServerError, "{}")])
        await model.load()
        XCTAssertEqual(model.phase, .hidden)
    }

    func testAFailedRefreshKeepsTheTiles() async throws {
        let (model, _) = try make([try Self.reply(), .json(.internalServerError, "{}")])
        await model.load()
        await model.load()
        guard case .ready(let tiles) = model.phase else { return XCTFail("lost the tiles: \(model.phase)") }
        XCTAssertEqual(tiles.count, 3)
    }

    func testACancelledFirstLoadChangesNothing() async throws {
        let (model, transport) = try make([.hang])
        let load = Task { await model.load() }
        let started = await waitUntil { await transport.sent.count >= 1 }
        XCTAssertTrue(started)
        load.cancel()
        await load.value
        XCTAssertEqual(model.phase, .loading)
    }

    func testACancelledLoadThatStillGetsABoardChangesNothing() async throws {
        let (model, transport) = try make([.gate])
        let load = Task { await model.load() }
        let started = await waitUntil { await transport.sent.count >= 1 }
        XCTAssertTrue(started)
        load.cancel()
        await transport.releaseGate(try Self.reply())
        await load.value
        XCTAssertEqual(model.phase, .loading)
    }

    func testALeaderboardsUpdatedHintReloadsOnlyWhileVisible() async throws {
        let hints = FakeHintStream()
        let reply = try Self.reply()
        let (model, transport) = try make([reply, reply, reply], hints: hints)
        await model.load()
        let task = Task { await model.observe() }
        addTeardownBlock { task.cancel() }
        _ = await waitUntil { await hints.subscriberCount > 0 }
        model.setVisible(false)

        await hints.send(.changed(.global, what: "leaderboards_updated", id: "1"))
        for _ in 0..<50 { await Task.yield() }
        let whileHidden = await getCount(transport)
        model.setVisible(true)
        let arrived = await waitUntil { await self.getCount(transport) == 2 }

        XCTAssertEqual(whileHidden, 1)
        XCTAssertTrue(arrived)
    }

    func testAHintWhileVisibleReloadsOnce() async throws {
        let hints = FakeHintStream()
        let reply = try Self.reply()
        let (model, transport) = try make([reply, reply, reply], hints: hints)
        await model.load()
        let task = Task { await model.observe() }
        addTeardownBlock { task.cancel() }
        _ = await waitUntil { await hints.subscriberCount > 0 }

        await hints.send(.changed(.global, what: "leaderboards_updated", id: "1"))
        let arrived = await waitUntil { await self.getCount(transport) == 2 }
        for _ in 0..<50 { await Task.yield() }
        let reads = await getCount(transport)

        XCTAssertTrue(arrived)
        XCTAssertEqual(reads, 2)
    }
}
