import MonacoAPI
import MonacoCore
import SwiftUI

enum MarketsSearchTab: String, CaseIterable {
    case top, stocks, people, cabals

    var title: String { rawValue.capitalized }

    #if DEBUG
    @MainActor static var initial = MarketsSearchTab.top
    #else
    static let initial = MarketsSearchTab.top
    #endif
}

struct MarketsSearch: View {
    let model: MonacoCore.StocksTabModel
    let query: String
    @Binding var foundNothing: Bool
    let open: (MarketAsset) -> Void

    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @State private var tab = MarketsSearchTab.initial
    @State private var people: PeopleSearchModel?
    @State private var cabals: CabalSearchModel?
    @State private var posts: MarketPostsModel?
    @State private var feed: FeedModel?

    private static let debounce: Duration = .milliseconds(300)
    private static let topStocks = 3
    private static let topPeople = 2

    private var trimmed: String { query.trimmingCharacters(in: .whitespacesAndNewlines) }

    private var users: [Components.Schemas.UserSummary] {
        if case .loaded(let users) = people?.state { users } else { [] }
    }

    private var cabalRows: [CabalSearchRow] {
        if case .rows(let rows) = cabals?.state { rows } else { [] }
    }

    private var items: [Components.Schemas.FeedItem] {
        if case .loaded(let items) = posts?.state { items } else { [] }
    }

    private var hasNothingYet: Bool {
        model.search.phase == .loaded && model.searchResults.isEmpty && users.isEmpty && cabalRows.isEmpty
            && items.isEmpty
    }

    private var hasFailed: Bool {
        if case .failed = people?.state { return true }
        if case .failed = cabals?.state { return true }
        if case .failed = posts?.state { return true }
        return false
    }

    private var isEmptyEverywhere: Bool {
        guard hasNothingYet, case .loaded = posts?.state, case .empty = cabals?.state
        else { return false }
        switch people?.state {
        case .idle, .loaded: return true
        default: return false
        }
    }

    var body: some View {
        Group {
            if isEmptyEverywhere {
                MarketsNoMatch(query: trimmed)
            } else if !trimmed.isEmpty {
                VStack(alignment: .leading, spacing: MonacoTheme.Space.sm) {
                    MonacoUnderlineTabs(
                        MarketsSearchTab.allCases, selection: $tab, identifier: { "markets-search-tab-\($0.rawValue)" },
                        label: \.title)
                    results
                }
            } else {
                Color.clear.frame(height: 0)
            }
        }
        .padding(.top, MonacoTheme.Space.sm)
        .task(id: trimmed) { await search() }
        .onChange(of: isEmptyEverywhere, initial: true) { _, isEmpty in foundNothing = isEmpty }
        .onChange(of: people?.toast) { _, toast in
            if let toast { toasts.current = MonacoToast(message: toast.message) }
        }
    }

    private func search() async {
        let people = PeopleSearchModel(api: environment.api, clock: ContinuousClock())
        let cabals = CabalSearchModel(api: environment.api, hints: environment.hints)
        let posts = MarketPostsModel(api: environment.api)
        (self.people, self.cabals, self.posts) = (people, cabals, posts)
        if feed == nil {
            feed = FeedModel(
                api: environment.api, viewerID: environment.viewer?.userID, hints: environment.hints,
                clock: ContinuousClock())
        }
        people.query = trimmed
        cabals.query = trimmed
        guard !trimmed.isEmpty else { return }
        try? await Task.sleep(for: Self.debounce)
        guard !Task.isCancelled else { return }
        async let foundCabals: Void = cabals.search()
        async let foundPosts: Void = posts.search(trimmed)
        _ = await (foundCabals, foundPosts)
    }

    @ViewBuilder private var results: some View {
        switch tab {
        case .top: top
        case .stocks: stocks(model.searchResults, pages: true)
        case .people: peopleTab
        case .cabals: cabalsTab
        }
    }

    private var top: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.l) {
            if hasNothingYet {
                if hasFailed {
                    MonacoErrorRow(thing: "results", identifier: "markets-search-failed") { Task { await search() } }
                } else {
                    MonacoRowSkeleton(rows: 4, markShape: .squircle(size: MarketsRowMetrics.logo))
                }
            } else if !(model.search.phase == .loaded && model.searchResults.isEmpty) {
                stocks(Array(model.searchResults.prefix(Self.topStocks)), pages: false)
            }
            if !users.isEmpty {
                section("People") { peopleRows(Array(users.prefix(Self.topPeople))) }
            }
            if model.searchResults.isEmpty, users.isEmpty, !cabalRows.isEmpty {
                section("Cabals") { cabalList(cabalRows) }
            }
            if let feed, !items.isEmpty {
                section("Posts") {
                    ForEach(items, id: \.id) { item in
                        FeedPost(item: item, now: WallClock.now()) {
                            PostReactionsSlot(item: item, model: feed) { reply(to: item) }
                        }
                        .padding(.horizontal, MonacoTheme.Space.gutter)
                        .padding(.bottom, MonacoTheme.Space.m)
                    }
                }
            }
        }
    }

    private func reply(to item: Components.Schemas.FeedItem) {
        switch FeedDestination.destination(for: item) {
        case .proposal(let id): environment.navigator.open(ProposalRoute(proposalID: id), in: .stocks)
        case .post(let id): environment.navigator.open(FeedItemRoute(itemID: id), in: .stocks)
        }
    }

    private func section(_ title: String, @ViewBuilder rows: () -> some View) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            MonacoSectionHeader(title).padding(.horizontal, MonacoTheme.Space.gutter)
            rows()
        }
    }

    @ViewBuilder private func stocks(_ rows: [MarketAsset], pages: Bool) -> some View {
        switch model.search.phase {
        case .failed:
            MonacoErrorRow(thing: "stocks", identifier: "assets-failed") { Task { await model.load() } }
        case .idle, .loading:
            MonacoRowSkeleton(rows: 4, markShape: .squircle(size: MarketsRowMetrics.logo))
        case .loaded where rows.isEmpty:
            MarketsSearchLine(text: "No stock by that name.").accessibilityIdentifier("assets-empty")
        case .loaded:
            LazyVStack(spacing: 0) {
                ForEach(rows) { asset in
                    stock(asset, isLast: asset.id == rows.last?.id)
                        .onAppear {
                            guard pages, model.hasMore, asset.id == rows.last?.id else { return }
                            Task { await model.loadMore() }
                        }
                }
            }
        }
    }

    @ViewBuilder private func stock(_ asset: MarketAsset, isLast: Bool) -> some View {
        let identifier = "assets-row-\(asset.symbol)"
        if asset.kind == .preIpo {
            MarketsPreIpoRow(asset: asset, isLast: isLast, identifier: identifier, open: open)
        } else {
            let lines = model.searchLines(for: asset)
            MarketsWatchRow(
                asset: asset, title: lines.title, subline: lines.subline, isLast: isLast, identifier: identifier,
                open: open)
        }
    }

    @ViewBuilder private var peopleTab: some View {
        switch people?.state {
        case .failed:
            MonacoErrorRow(thing: "people", identifier: "markets-people-failed") { people?.retry() }
        case .idle where trimmed.count < PeopleSearchModel.minimumLength:
            MarketsSearchLine(text: "Type two letters to find people.")
        case .loaded where users.isEmpty:
            MarketsSearchLine(text: "No one by that name.")
        case .loaded:
            peopleRows(users)
        case .idle, .loading, nil:
            MonacoRowSkeleton(rows: 4, markShape: .circle)
        }
    }

    private func peopleRows(_ rows: [Components.Schemas.UserSummary]) -> some View {
        VStack(spacing: 0) {
            ForEach(rows, id: \.userId) { user in
                MarketsPersonRow(
                    person: FriendsPerson(user), isViewer: user.userId == environment.viewer?.userID,
                    isBusy: people?.isToggling(user.userId) == true, isLast: user.userId == rows.last?.userId
                ) {
                    Task { await people?.toggleFollow(user.userId) }
                }
            }
        }
    }

    @ViewBuilder private var cabalsTab: some View {
        switch cabals?.state {
        case .failed:
            MonacoErrorRow(thing: "cabals", identifier: "markets-cabals-failed") { Task { await cabals?.search() } }
        case .empty:
            MarketsSearchLine(text: "No cabal by that name.")
        case .rows(let rows):
            cabalList(rows)
        case .loading, nil:
            MonacoRowSkeleton(rows: 4, markShape: .tile)
        }
    }

    private func cabalList(_ rows: [CabalSearchRow]) -> some View {
        LazyVStack(spacing: 0) {
            ForEach(rows) { row in
                MarketsCabalRow(row: row, isLast: row.id == rows.last?.id) {
                    environment.navigator.open(CabalRoute(id: row.id), in: .stocks)
                }
                .onAppear {
                    guard row.id == rows.last?.id, cabals?.canLoadMore == true else { return }
                    Task { await cabals?.loadMore() }
                }
            }
        }
    }
}

private struct MarketsSearchLine: View {
    let text: String

    var body: some View {
        Text(text)
            .font(MonacoTheme.Typo.body)
            .foregroundStyle(MonacoTheme.secondaryText)
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .padding(.vertical, MonacoTheme.Space.l)
    }
}

private struct MarketsNoMatch: View {
    let query: String

    private static let top: CGFloat = 130

    var body: some View {
        VStack(spacing: MonacoTheme.Space.s) {
            MonacoDome { Image(monaco: .search).font(MonacoTheme.Typo.headline) }
                .accessibilityHidden(true)
            Text("No “\(query)”")
                .font(MonacoTheme.Typo.title)
                .foregroundStyle(MonacoTheme.primaryText)
                .accessibilityAddTraits(.isHeader)
            Text("Only stocks on Solana show here.")
                .font(MonacoTheme.Typo.body)
                .foregroundStyle(MonacoTheme.secondaryText)
        }
        .multilineTextAlignment(.center)
        .frame(maxWidth: .infinity)
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .padding(.top, Self.top)
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("assets-empty")
    }
}

private struct MarketsPersonRow: View {
    let person: FriendsPerson
    let isViewer: Bool
    let isBusy: Bool
    let isLast: Bool
    let toggle: () -> Void

    var body: some View {
        NavigationLink(value: AnyAppRoute(UserProfileRoute(userID: person.id, preview: person.preview))) {
            MarketsRowFrame(isLast: isLast) {
                MonacoAvatar(
                    photoURL: person.photoURL, displayName: person.name, size: MarketsRowMetrics.logo, seed: person.id)
            } labels: {
                Text(person.name).font(MonacoTheme.Typo.headline).foregroundStyle(MonacoTheme.primaryText)
                Text("@\(person.handle)").font(MonacoTheme.Typo.subhead).foregroundStyle(MonacoTheme.secondaryText)
            } trailing: {
                if !isViewer {
                    Button(person.followedByMe ? "Following" : "Follow", action: toggle)
                        .buttonStyle(.monacoCompact)
                        .disabled(isBusy)
                        .accessibilityLabel(
                            person.followedByMe ? "Following \(person.name)" : "Follow \(person.name)"
                        )
                        .accessibilityIdentifier("markets-follow-\(person.id)")
                }
            }
        }
        .buttonStyle(.monacoRow)
        .accessibilityIdentifier("markets-person-\(person.handle)")
    }
}

private struct MarketsCabalRow: View {
    let row: CabalSearchRow
    let isLast: Bool
    let open: () -> Void

    var body: some View {
        Button(action: open) {
            MarketsRowFrame(isLast: isLast, mark: MarketsRowMetrics.crest) {
                CabalMark(groupId: row.id, name: row.name, size: MarketsRowMetrics.crest, pictureUrl: row.pictureURL)
            } labels: {
                Text(row.name).font(MonacoTheme.Typo.headline).foregroundStyle(MonacoTheme.primaryText)
                Text(row.detail).font(MonacoTheme.Typo.subhead).foregroundStyle(MonacoTheme.secondaryText)
            } trailing: {
                if row.action == .member {
                    Text("Joined").font(MonacoTheme.Typo.subhead).foregroundStyle(MonacoTheme.secondaryText)
                }
            }
            .padding(.vertical, MonacoTheme.Space.s)
        }
        .buttonStyle(.monacoRow)
        .accessibilityIdentifier("markets-cabal-\(row.id)")
    }
}
