import Foundation
import MonacoAPI
import Observation

public enum LeaderboardBoard: Hashable, Sendable {
    case cabals
    case people
    case cabalMembers(id: String)
}

public enum LeaderboardFilter: Hashable, Sendable {
    case everyone
    case friends
}

public struct LeaderboardQuery: Hashable, Sendable {
    public var board: LeaderboardBoard
    public var range: LeaderboardRange
    public var filter: LeaderboardFilter
    public var sort = LeaderboardSort.returnPercent
    public var membership = LeaderboardMembership.all
    public var minimumMembers = LeaderboardMinimumMembers.any
}

extension LeaderboardQuery {
    mutating func apply(_ filters: LeaderboardFilters, scoped: Bool = true) {
        sort = filters.sort
        switch board {
        case .cabals:
            membership = filters.membership
            minimumMembers = filters.minimumMembers
        case .people:
            if scoped { filter = filters.scope.filter }
        case .cabalMembers:
            break
        }
    }
}

@Observable
@MainActor
public final class LeaderboardLoader {
    public enum Phase: Equatable, Sendable {
        case loading
        case empty
        case loaded
        case failed(APIError)
    }

    public private(set) var query: LeaderboardQuery
    public private(set) var computedAt: Date?
    public private(set) var toast: String?

    private let api: APIClient
    private let hints: any HintSource
    private var me: LeaderboardRowView?
    private var loadTask: Task<Void, Never>?

    @ObservationIgnored private lazy var pager = CursorPager<LeaderboardRowView> { [weak self, api] cursor in
        guard let query = await self?.query else { throw CancellationError() }
        do {
            let page = try await Self.page(query, cursor: cursor, api: api)
            await self?.notePage(page, for: query)
            return (page.rows.map(LeaderboardRowView.init), page.nextCursor)
        } catch {
            if !Task.isCancelled { await self?.noteFailure(APIError(error), for: query) }
            throw error
        }
    }

    @ObservationIgnored private lazy var refresher = HintRefresher { [weak self] in await self?.refresh() }

    public init(
        board: LeaderboardBoard, range: LeaderboardRange = .all, filter: LeaderboardFilter = .everyone,
        filters: LeaderboardFilters = .standard, api: APIClient, hints: any HintSource
    ) {
        var initial = LeaderboardQuery(board: board, range: range, filter: filter)
        initial.apply(filters, scoped: false)
        query = initial
        self.api = api
        self.hints = hints
    }

    public var range: LeaderboardRange { query.range }
    public var filter: LeaderboardFilter { query.filter }

    public var rows: [LeaderboardRowView] {
        pager.items.map { row in
            var row = row
            row.isViewer = row.id == me?.id
            return row
        }
    }

    public var pinnedMe: LeaderboardRowView? {
        guard let me, !pager.items.contains(where: { $0.id == me.id }) else { return nil }
        return me
    }

    public var phase: Phase {
        if filter == .friends, pager.phase == .exhausted, !pager.items.contains(where: { $0.id != me?.id }) {
            return .empty
        }
        guard pager.items.isEmpty else { return .loaded }
        return switch pager.phase {
        case .failed(let error): .failed(error)
        case .exhausted: pinnedMe == nil ? .empty : .loaded
        case .idle, .loadingFirst, .loadingMore: .loading
        }
    }

    public var isLoading: Bool { pager.phase == .loadingFirst }

    public var isLoadingMore: Bool { pager.phase == .loadingMore }

    public var hasMore: Bool {
        switch pager.phase {
        case .idle, .loadingMore: !pager.items.isEmpty
        case .loadingFirst, .exhausted, .failed: false
        }
    }

    public func freshness(now: Date) -> String? {
        computedAt.map { freshnessLabel(computedAt: $0, now: now) }
    }

    public func load() async {
        if pager.items.isEmpty {
            await pager.loadFirst()
        } else {
            await refresh()
        }
    }

    public func reload() async {
        await refresh(toastsFailure: true)
    }

    public func loadMore() async {
        await pager.loadMore()
    }

    public func select(range: LeaderboardRange) {
        guard range != query.range || isFailed else { return }
        query.range = range
        replaceRows()
    }

    public func select(filter: LeaderboardFilter) {
        guard filter != query.filter || isFailed else { return }
        query.filter = filter
        replaceRows()
    }

    public func select(filters: LeaderboardFilters) {
        var next = query
        next.apply(filters)
        guard next != query || isFailed else { return }
        query = next
        replaceRows()
    }

    public func retry() {
        replaceRows()
    }

    public func observe() async {
        await refresher.observe(hints.hints(matching: .global(what: "leaderboards_updated")))
    }

    public func setVisible(_ visible: Bool) {
        refresher.setVisible(visible)
    }

    public func dismissToast() {
        toast = nil
    }

    private var isFailed: Bool {
        if case .failed = pager.phase { return true }
        return false
    }

    private func replaceRows() {
        loadTask?.cancel()
        loadTask = Task { [weak self] in
            guard !Task.isCancelled else { return }
            await self?.pager.loadFirst()
        }
    }

    private func refresh(toastsFailure: Bool = false) async {
        let depth = pager.items.count
        let issued = query
        do {
            let read = try await readRows(upTo: depth, for: issued)
            guard issued == query else { return }
            notePage(read.lastPage, for: issued)
            pager.replace(items: read.rows, nextCursor: read.nextCursor)
        } catch {
            guard toastsFailure, issued == query, !Task.isCancelled else { return }
            toast = ToastCopy.message(for: APIError(error))
        }
    }

    private func readRows(upTo depth: Int, for issued: LeaderboardQuery) async throws -> (
        rows: [LeaderboardRowView], nextCursor: String?, lastPage: Components.Schemas.LeaderboardPage
    ) {
        var rows: [LeaderboardRowView] = []
        var seen: Set<String> = []
        var cursor: String?
        while true {
            let page = try await Self.page(issued, cursor: cursor, api: api)
            let added = page.rows.map(LeaderboardRowView.init).filter { seen.insert($0.id).inserted }
            rows += added
            cursor = page.nextCursor
            guard rows.count < depth, cursor != nil, !added.isEmpty else { return (rows, cursor, page) }
        }
    }

    private func notePage(_ page: Components.Schemas.LeaderboardPage, for fetched: LeaderboardQuery) {
        guard fetched == query else { return }
        computedAt = page.computedAt
        me = page.me.map(LeaderboardRowView.init(me:))
    }

    private func noteFailure(_ error: APIError, for fetched: LeaderboardQuery) {
        guard fetched == query, !pager.items.isEmpty else { return }
        toast = ToastCopy.message(for: error)
    }

    private nonisolated static func page(
        _ query: LeaderboardQuery, cursor: String?, api: APIClient
    ) async throws -> Components.Schemas.LeaderboardPage {
        try await api.read { client in
            switch query.board {
            case .cabals:
                try await client.getCabalsLeaderboard(
                    query: .init(
                        range: query.range.generated, cursor: cursor, sort: query.sort.generated,
                        membership: query.membership.generated, minMembers: query.minimumMembers.generated)
                ).ok.body.json
            case .people:
                try await client.getPeopleLeaderboard(
                    query: .init(
                        range: query.range.generated, cursor: cursor,
                        filter: query.filter == .friends ? .friends : .all, sort: query.sort.generated)
                ).ok.body.json
            case .cabalMembers(let id):
                try await client.getCabalLeaderboard(
                    path: .init(id: id), query: .init(range: query.range.generated, cursor: cursor)
                ).ok.body.json
            }
        }
    }
}

public struct FriendsPlace: Equatable, Sendable {
    public let rank: Int
    public let total: Int?

    public var text: String {
        let place = ProfileCopy.ordinal(rank)
        return total.map { "\(place) of \($0)" } ?? place
    }
}

extension LeaderboardLoader {
    public static func friends(
        range: LeaderboardRange = .oneMonth, api: APIClient, hints: any HintSource
    ) -> LeaderboardLoader {
        var filters = LeaderboardFilters.standard
        filters.sort = .pnlAmount
        return LeaderboardLoader(
            board: .people, range: range, filter: .friends, filters: filters, api: api, hints: hints)
    }

    public var friendsPlace: FriendsPlace? {
        guard phase == .loaded, let me = pinnedMe ?? rows.first(where: \.isViewer) else { return nil }
        return FriendsPlace(rank: me.rank, total: hasMore || pinnedMe != nil ? nil : rows.count)
    }
}
