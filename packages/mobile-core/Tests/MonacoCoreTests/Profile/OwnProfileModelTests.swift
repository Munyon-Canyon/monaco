import Foundation
import MonacoAPI
import MonacoCore
import MonacoTestSupport
import XCTest

@MainActor
final class OwnProfileModelTests: XCTestCase {
    private static let userID = "01890a5d-ac96-774b-bcce-b302099a8070"

    func testOrdinalsUseTheEnglishSuffixes() async throws {
        let expected = [
            1: "1st", 2: "2nd", 3: "3rd", 4: "4th", 11: "11th", 12: "12th", 13: "13th", 21: "21st",
            22: "22nd", 23: "23rd", 101: "101st", 111: "111th",
        ]
        for (n, text) in expected { XCTAssertEqual(ProfileCopy.ordinal(n), text) }
    }

    func testTheCardAndCountsReadTheProfile() async throws {
        var user = Components.Schemas.PublicProfile.sampleOwn
        user.displayName = " Andres "
        user.bio = "Building Monaco. Long NVDA, short sleep."

        let (model, _, _) = try make([.profile(user)])
        XCTAssertNil(model.card)
        await model.load()

        let card = try XCTUnwrap(model.card)
        XCTAssertEqual(card.displayName, "Andres")
        XCTAssertEqual(card.handle, "andres")
        XCTAssertEqual(card.bio, "Building Monaco. Long NVDA, short sleep.")
        XCTAssertEqual(model.counts, OwnProfileCounts(followers: 12, following: 8))
    }

    func testAFailedReloadKeepsWhatWasShown() async throws {
        let (model, _, _) = try make([.profile(.sampleOwn), .failure])
        await model.load()

        await model.load()

        XCTAssertEqual(model.phase, .loaded)
        XCTAssertEqual(model.card?.displayName, "Andres")
    }

    func testTheReadAsksForTheViewersOwnUser() async throws {
        let (model, transport, _) = try make([.profile(.sampleOwn)])

        await model.load()

        let sent = await transport.sent
        XCTAssertEqual(sent.map(\.method), [.get])
        XCTAssertEqual(sent.map(\.path), ["/v1/users/\(Self.userID)"])
    }

    func testABalanceChangedHintAndAResyncReloadAndAPingDoesNot() async throws {
        var richer = Components.Schemas.PublicProfile.sampleOwn
        richer.followerCount = 13
        var richest = richer
        richest.followerCount = 14
        let (model, transport, hints) = try make([.profile(.sampleOwn), .profile(richer), .profile(richest)])
        await model.load()
        let observer = Task { await model.observe() }
        addTeardownBlock { observer.cancel() }
        await hints.waitForSubscribers(1)

        await hints.send(.changed(.user(Self.userID), what: "ping_echoed", id: "1"))
        for _ in 0..<50 { await Task.yield() }
        let afterPing = await transport.sent.count
        XCTAssertEqual(afterPing, 1)

        await hints.send(.changed(.user(Self.userID), what: "balance_changed", id: "2"))
        let reloaded = await waitUntil { model.counts?.followers == 13 }
        XCTAssertTrue(reloaded)

        await hints.send(.resync)
        let resynced = await waitUntil { model.counts?.followers == 14 }
        XCTAssertTrue(resynced)
        let count = await transport.sent.count
        XCTAssertEqual(count, 3)
    }

    private enum Script {
        case profile(Components.Schemas.PublicProfile)
        case failure

        func reply() throws -> StubTransport.Reply {
            switch self {
            case .profile(let user):
                let encoder = JSONEncoder()
                encoder.dateEncodingStrategy = .iso8601
                return .json(.ok, String(decoding: try encoder.encode(user), as: UTF8.self))
            case .failure:
                return .failure(URLError(.notConnectedToInternet))
            }
        }
    }

    private func make(_ script: [Script]) throws -> (OwnProfileModel, StubTransport, FakeHintStream) {
        let transport = StubTransport(scripted: try script.map { try $0.reply() })
        let hints = FakeHintStream()
        let model = OwnProfileModel(
            api: APIClient(serverURL: testServerURL, tokens: StubTokenProvider(token: "token-1"), transport: transport),
            hints: hints, viewerID: Self.userID)
        return (model, transport, hints)
    }

    private func waitUntil(_ predicate: @escaping () -> Bool) async -> Bool {
        for _ in 0..<50_000 {
            if predicate() { return true }
            await Task.yield()
        }
        return predicate()
    }
}
