import Foundation
import MonacoAPI
import Observation

public struct AssetPost: Identifiable, Equatable, Sendable {
    public let id: String
    public let authorID: String?
    public let authorName: String
    public let photoURL: String?
    public let context: String
    public let body: String
    public let replyCount: Int
    public let destination: FeedDestination

    public init?(_ item: Components.Schemas.FeedItem, now: Date) {
        guard let name = FeedPostFacts.text(item.actorName), let body = FeedPostFacts.text(item.body) else {
            return nil
        }
        id = item.id
        authorID = item.actorId
        authorName = name
        photoURL = item.actorPhotoUrl
        let age = RelativeTimeFormatter.label(date: item.createdAt, now: now)
        context = [FeedPostFacts.text(item.cabalName), age].compactMap { $0 }.joined(separator: " · ")
        self.body = body
        replyCount = Int(item.replyCount)
        destination = .destination(for: item)
    }
}

public struct AssetTrader: Identifiable, Equatable, Sendable {
    public let id: String
    public let userID: String
    public let name: String
    public let photoURL: String?
    public let at: Date

    public init?(_ item: Components.Schemas.FeedItem) {
        switch FeedPostKind(item.kind) {
        case .result:
            guard let caller = item.caller, let filledAt = item.filledAt else { return nil }
            (userID, name, photoURL, at) = (caller.id, caller.name, caller.photoUrl, filledAt)
        case .trade:
            guard let actorID = item.actorId, let actorName = item.actorName else { return nil }
            (userID, name, photoURL, at) = (actorID, actorName, item.actorPhotoUrl, item.createdAt)
        default:
            return nil
        }
        id = item.id
    }

    public static func placed(
        _ traders: [AssetTrader], from start: Date, to end: Date, limit: Int = 3, spacing: Double = 0.14
    ) -> [(trader: AssetTrader, position: Double)] {
        let length = end.timeIntervalSince(start)
        guard length > 0 else { return [] }
        var placed: [(trader: AssetTrader, position: Double)] = []
        for trader in traders.sorted(by: { $0.at > $1.at }) where placed.count < limit {
            let position = trader.at.timeIntervalSince(start) / length
            guard (0...1).contains(position), placed.allSatisfy({ abs($0.position - position) >= spacing }) else {
                continue
            }
            placed.append((trader, position))
        }
        return placed
    }
}

@Observable
@MainActor
public final class AssetDiscussionModel {
    public static let kinds = "proposal,reply"
    static let tradeKinds = "trade,result"
    static let pageSize = 20
    static let tradersRequested = 50

    public let posts: CursorPager<AssetPost>
    public private(set) var traders: [AssetTrader] = []

    private let api: APIClient
    private let symbol: String
    private let hints: any HintSource
    private let refresher: HintRefresher

    public init(
        api: APIClient, symbol: String, hints: any HintSource, now: @escaping @Sendable () -> Date = WallClock.now
    ) {
        self.api = api
        self.symbol = symbol
        self.hints = hints
        let pager = CursorPager<AssetPost> { cursor in
            var after = cursor
            while true {
                let asked = after
                let page = try await api.read { client in
                    try await client.getFeed(
                        query: .init(kind: Self.kinds, symbol: symbol, cursor: asked, limit: Self.pageSize)
                    ).ok.body.json
                }
                let posts = page.items.compactMap { AssetPost($0, now: now()) }
                guard posts.isEmpty, let next = page.nextCursor, next != asked else { return (posts, page.nextCursor) }
                after = next
            }
        }
        posts = pager
        let hook = DiscussionReloadHook()
        refresher = HintRefresher(minInterval: HintRefresher.feedInterval) { await hook.run?() }
        hook.run = { [weak self] in await self?.refresh() }
    }

    public func load() async {
        async let listed: Void = posts.items.isEmpty ? posts.loadFirst() : posts.refreshFirstPage()
        async let traded: Void = loadTraders()
        _ = await (listed, traded)
    }

    public func retry() async {
        await posts.loadMore()
        if case .failed = posts.phase { await load() }
    }

    public func observe() async { await refresher.observe(hints.hints(matching: .global(what: "feed"))) }

    public func setVisible(_ visible: Bool) { refresher.setVisible(visible) }

    private func refresh() async {
        async let listed: Void = posts.refreshFirstPage()
        async let traded: Void = loadTraders()
        _ = await (listed, traded)
    }

    private func loadTraders() async {
        let symbol = symbol
        guard
            let page = try? await api.read({
                try await $0.getFeed(
                    query: .init(kind: Self.tradeKinds, symbol: symbol, scope: .network, limit: Self.tradersRequested)
                ).ok.body.json
            })
        else { return }
        traders = page.items.compactMap(AssetTrader.init)
    }
}

@Observable
@MainActor
public final class MarketPostsModel {
    public static let limit = 3

    public private(set) var state: LoadState<[Components.Schemas.FeedItem]> = .loading
    private let api: APIClient

    public init(api: APIClient) { self.api = api }

    public func search(_ text: String) async {
        do {
            let page = try await api.read { client in
                try await client.getFeed(
                    query: .init(kind: AssetDiscussionModel.kinds, q: text, limit: Self.limit)
                ).ok.body.json
            }
            guard !Task.isCancelled else { return }
            state = .loaded(page.items)
        } catch {
            guard !Task.isCancelled else { return }
            state = .failed(APIError(error))
        }
    }
}

private final class DiscussionReloadHook { var run: (@MainActor () async -> Void)? }
