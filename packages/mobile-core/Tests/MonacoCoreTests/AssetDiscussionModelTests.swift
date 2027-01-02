import Foundation
import HTTPTypes
import MonacoAPI
import MonacoCore
import MonacoTestSupport
import OpenAPIRuntime
import Synchronization
import XCTest

@MainActor
final class AssetDiscussionModelTests: XCTestCase {
    func testOnlyItemsSomeoneWroteBecomePostsAndAnEmptyPageKeepsReading() async throws {
        let transport = FeedTransport([
            try Self.page([Self.item("1", body: nil), Self.item("2", body: "  ")], cursor: "next"),
            try Self.page([Self.item("3", body: "Buying more.")], cursor: nil),
        ])
        let model = makeModel(transport)

        await model.posts.loadFirst()

        XCTAssertEqual(model.posts.items.map(\.id), ["3"])
        XCTAssertEqual(model.posts.items.first?.context, "AC Capital · 2h")
        XCTAssertEqual(model.posts.items.first?.replyCount, 4)
        XCTAssertEqual(model.posts.phase, .exhausted)
        XCTAssertEqual(transport.sent.count, 2)
        XCTAssertTrue(transport.sent.allSatisfy { $0.contains("symbol=NVDAx") }, "\(transport.sent)")
    }

    func testTheChartMarksFilledTradesOfPeopleInTheNetwork() async throws {
        var filled = Self.item("r", body: nil)
        filled.kind = "result"
        filled.caller = .init(id: "u9", name: "Theo", photoUrl: nil)
        filled.filledAt = Self.now.addingTimeInterval(-60)
        let page = try Self.page([filled, Self.item("p", body: "Not a trade")], cursor: nil)
        let transport = FeedTransport([page, page])
        let model = makeModel(transport)

        await model.load()

        XCTAssertEqual(model.traders.map(\.userID), ["u9"])
        XCTAssertTrue(transport.sent.contains { $0.contains("scope=network") }, "\(transport.sent)")
    }

    func testFacesOnTheChartAreTheNewestThatDoNotOverlap() {
        let end = Self.now
        let start = end.addingTimeInterval(-1_000)
        let traders = [-2_000, -900, -850, -400, -100, -50].compactMap { offset -> AssetTrader? in
            var item = Self.item("\(offset)", body: nil)
            item.kind = "result"
            item.caller = .init(id: "u\(offset)", name: "N", photoUrl: nil)
            item.filledAt = end.addingTimeInterval(TimeInterval(offset))
            return AssetTrader(item)
        }

        let placed = AssetTrader.placed(traders, from: start, to: end)

        XCTAssertEqual(placed.map(\.trader.id), ["-50", "-400", "-850"])
        XCTAssertTrue(AssetTrader.placed(traders, from: end, to: end).isEmpty)
    }

    func testAFailedPostSearchClearsTheLastAnswer() async throws {
        let api = makeAPI(FeedTransport([try Self.page([Self.item("1", body: "Hi")], cursor: nil)]))
        let model = MarketPostsModel(api: api)
        await model.search("nvda")
        XCTAssertEqual(Self.ids(model.state), ["1"])

        await model.search("tsla")

        guard case .failed = model.state else { return XCTFail("a failed read looks like no posts: \(model.state)") }
    }

    private static func ids(_ state: LoadState<[Components.Schemas.FeedItem]>) -> [String]? {
        if case .loaded(let items) = state { items.map(\.id) } else { nil }
    }

    func testComingBackKeepsTheOlderPosts() async throws {
        let first = try Self.page([Self.item("1", body: "One.")], cursor: "next")
        let transport = FeedTransport([first, try Self.page([Self.item("2", body: "Two.")], cursor: nil), first, first])
        let model = makeModel(transport)
        await model.posts.loadFirst()
        await model.posts.loadMore()

        await model.load()

        XCTAssertEqual(model.posts.items.map(\.id), ["1", "2"])
    }

    func testTryAgainReadsTheListWhenThereIsNoNextPage() async throws {
        let transport = FeedTransport([try Self.page([Self.item("1", body: "One.")], cursor: nil)])
        let model = makeModel(transport)
        await model.posts.loadFirst()
        await model.posts.refreshFirstPage()
        let asked = transport.sent.count

        await model.retry()

        XCTAssertGreaterThan(transport.sent.count, asked)
        XCTAssertEqual(model.posts.items.map(\.id), ["1"])
    }

    nonisolated private static let now = Date(timeIntervalSince1970: 1_793_750_400)

    private func makeModel(_ transport: FeedTransport) -> AssetDiscussionModel {
        AssetDiscussionModel(api: makeAPI(transport), symbol: "NVDAx", hints: FakeHintStream(), now: { Self.now })
    }

    private func makeAPI(_ transport: FeedTransport) -> APIClient {
        APIClient(serverURL: testServerURL, tokens: StubTokenProvider(token: "token-1"), transport: transport)
    }

    private static func item(_ id: String, body: String?) -> Components.Schemas.FeedItem {
        var item = Components.Schemas.FeedItem.results[0]
        item.id = id
        item.kind = "proposal"
        item.caller = nil
        item.body = body
        item.actorName = "Maya Chen"
        item.cabalName = "AC Capital"
        item.replyCount = 4
        item.createdAt = now.addingTimeInterval(-7_200)
        return item
    }

    private static func page(_ items: [Components.Schemas.FeedItem], cursor: String?) throws -> String {
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        return String(
            decoding: try encoder.encode(Components.Schemas.FeedPage(items: items, nextCursor: cursor)), as: UTF8.self)
    }
}

private final class FeedTransport: ClientTransport, Sendable {
    private let pages: Mutex<[String]>
    private let paths = Mutex<[String]>([])

    init(_ pages: [String]) { self.pages = Mutex(pages) }

    var sent: [String] { paths.withLock { $0 } }

    func send(_ request: HTTPRequest, body _: HTTPBody?, baseURL _: URL, operationID _: String) async throws
        -> (HTTPResponse, HTTPBody?)
    {
        paths.withLock { $0.append(request.path ?? "") }
        guard let page = pages.withLock({ $0.isEmpty ? nil : $0.removeFirst() }) else {
            throw URLError(.badServerResponse)
        }
        var response = HTTPResponse(status: .ok)
        response.headerFields[.contentType] = "application/json"
        return (response, HTTPBody(Data(page.utf8)))
    }
}
