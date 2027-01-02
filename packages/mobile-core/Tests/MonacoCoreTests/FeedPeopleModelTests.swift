import MonacoAPI
import MonacoTestClock
import MonacoTestSupport
import XCTest

@testable import MonacoCore

@MainActor
final class FeedPeopleModelTests: XCTestCase {
    private typealias Row = Components.Schemas.LeaderboardRow
    private typealias Match = Components.Schemas.ContactMatch

    private func match(_ id: String, followed: Bool = false) -> Match {
        Match(userId: id, handle: id, displayName: id.capitalized, photoUrl: nil, followedByMe: followed)
    }

    private func pick(_ ranked: [Row], followed: [Row] = [], contacts: [Match] = []) -> [FeedPerson] {
        FeedPeopleModel.pick(ranked: ranked, followed: followed, contacts: contacts)
    }

    func testThreeLeadersThenAContact() async throws {
        let ranked = (1...6).map { Row.sample(rank: $0, id: "u\($0)", name: "U\($0)", returnBps: 2_100) }
        let people = pick(ranked, contacts: [match("kai"), match("ann")])
        XCTAssertEqual(people.map(\.id), ["u1", "u2", "u3", "kai"])
        XCTAssertEqual(people.map(\.note).first, "Up 21.0% this month")
        XCTAssertEqual(people.last?.note, "In your contacts")
        XCTAssertEqual(pick(ranked).count, 4)
    }

    func testNobodyAlreadyFollowedDownOrTwiceIsOffered() async throws {
        let ranked = [
            Row.sample(rank: 1, id: "followed", name: "F"), .sample(rank: 2, id: "friend", name: "K"),
            .sample(rank: 3, id: "down", name: "D", returnBps: -50),
            .sample(rank: 4, id: "flat", name: "Z", returnBps: nil),
            .sample(rank: 5, id: "up", name: "U"),
        ]
        let people = pick(
            ranked, followed: [ranked[0]], contacts: [match("friend"), match("known", followed: true)])
        XCTAssertEqual(people.map(\.id), ["up", "friend"])
    }

    func testAFailedFollowGoesBackAndSaysSo() async throws {
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        let page = String(
            decoding: try encoder.encode(Components.Schemas.LeaderboardPage.samplePeople(count: 1)), as: UTF8.self)
        let contacts =
            #"{"items":[{"user_id":"kai","handle":"kai","display_name":"Kai","photo_url":null,"#
            + #""followed_by_me":false}],"next_cursor":null}"#
        let transport = StubTransport(routes: [
            "/v1/leaderboards/people?range=1M&limit=50&filter=all": [.json(.ok, page)],
            "/v1/leaderboards/people?range=1M&limit=50&filter=friends": [.json(.ok, page)],
            "/v1/me/contacts/matches?limit=50": [.json(.ok, contacts)],
            "/v1/users/kai/follow": [
                .json(.ok, #"{"following":true}"#), .json(.internalServerError, "{}"),
            ],
        ])
        let model = FeedPeopleModel(
            api: APIClient(serverURL: testServerURL, tokens: StubTokenProvider(token: "token"), transport: transport))
        await model.load()
        XCTAssertEqual(model.people?.map(\.id), ["kai"])
        await model.toggle("kai")
        XCTAssertEqual(model.people?.first?.followedByMe, true)
        await model.toggle("kai")
        XCTAssertEqual(model.people?.first?.followedByMe, true)
        XCTAssertEqual(model.failureTick, 1)
    }

    func testAFailedLoadIsNotNobodyAndTheNextOneFillsIt() async throws {
        let ranked = Components.Schemas.LeaderboardPage.samplePeople(count: 1)
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        let page = String(decoding: try encoder.encode(ranked), as: UTF8.self)
        var nobody = ranked
        nobody.rows = []
        let empty = String(decoding: try encoder.encode(nobody), as: UTF8.self)
        let down = StubTransport.Reply.failure(URLError(.notConnectedToInternet))
        let transport = StubTransport(routes: [
            "/v1/leaderboards/people?range=1M&limit=50&filter=all": [down, .json(.ok, page)],
            "/v1/leaderboards/people?range=1M&limit=50&filter=friends": [down, .json(.ok, empty)],
            "/v1/me/contacts/matches?limit=50": [down, .json(.ok, #"{"items":[],"next_cursor":null}"#)],
        ])
        let model = FeedPeopleModel(
            api: APIClient(serverURL: testServerURL, tokens: StubTokenProvider(token: "token"), transport: transport))
        await model.load()
        XCTAssertNil(model.people)
        XCTAssertTrue(model.didFail)
        await model.load()
        XCTAssertEqual(model.people?.count, 1)
        XCTAssertFalse(model.didFail)
    }
}
