import Foundation
import MonacoAPI
import Observation

@Observable
@MainActor
public final class AccountActivityModel {
    public enum Phase: Equatable, Sendable {
        case loading
        case empty
        case failed(APIError)
        case loaded
    }

    public enum Filter: CaseIterable, Hashable, Sendable {
        case all
        case incoming
        case outgoing
        case pending
    }

    public static let refreshingHints = ["balance_changed", "cashout_changed"]

    public private(set) var toast: String?
    public var filter: Filter = .all

    private let api: APIClient
    private let hints: any HintSource
    private let clock: @Sendable () -> Date
    private let locale: Locale

    @ObservationIgnored private lazy var pager = CursorPager<AccountActivityRow> {
        [weak self, api, clock, locale] cursor in
        do {
            let page = try await api.read { client in
                try await client.getMyTxns(query: .init(limit: 30, cursor: cursor)).ok.body.json
            }
            let now = clock()
            return (try page.items.map { try AccountActivityRow($0, now: now, locale: locale) }, page.nextCursor)
        } catch {
            if !Task.isCancelled { await self?.noteFailure(APIError(error)) }
            throw error
        }
    }

    @ObservationIgnored private lazy var refresher = HintRefresher { [weak self] in await self?.refresh() }

    public init(
        api: APIClient, hints: any HintSource, clock: @escaping @Sendable () -> Date,
        locale: Locale = .autoupdatingCurrent
    ) {
        self.api = api
        self.hints = hints
        self.clock = clock
        self.locale = locale
    }

    public var rows: [AccountActivityRow] { pager.items }

    public var visibleRows: [AccountActivityRow] {
        switch filter {
        case .all: rows
        case .incoming: rows.filter(\.isIncoming)
        case .outgoing: rows.filter { !$0.isIncoming }
        case .pending: rows.filter { $0.status == .pending }
        }
    }

    public var hasMore: Bool {
        switch pager.phase {
        case .idle, .loadingMore: true
        case .exhausted, .loadingFirst, .failed: false
        }
    }

    public var isFilterEmpty: Bool {
        filter != .all && !rows.isEmpty && visibleRows.isEmpty && pager.phase == .exhausted
    }

    public var isLoadingMore: Bool { pager.phase == .loadingMore }

    public var phase: Phase {
        guard pager.items.isEmpty else { return .loaded }
        return switch pager.phase {
        case .failed(let error): .failed(error)
        case .exhausted: .empty
        case .idle, .loadingFirst, .loadingMore: .loading
        }
    }

    public func load() async {
        if pager.items.isEmpty {
            await pager.loadFirst()
        } else {
            await refresh()
        }
    }

    public func refresh() async {
        await pager.refreshFirstPage()
    }

    public func loadMore() async {
        let shown = visibleRows.count
        repeat {
            let before = rows.count
            await pager.loadMore()
            if rows.count == before { break }
        } while visibleRows.count == shown && hasMore && !Task.isCancelled
    }

    public func fillFilter() async {
        while filter != .all, visibleRows.isEmpty, hasMore, !Task.isCancelled {
            let before = rows.count
            await pager.loadMore()
            if rows.count == before, hasMore { break }
        }
    }

    public func observe() async {
        await refresher.observe(Self.refreshingHints.map { hints.hints(matching: .user(what: $0)) })
    }

    public func setVisible(_ visible: Bool) {
        refresher.setVisible(visible)
    }

    public func dismissToast() {
        toast = nil
    }

    private func noteFailure(_ error: APIError) {
        if !pager.items.isEmpty, !BackgroundRefresh.isActive { toast = ToastCopy.message(for: error) }
    }
}
