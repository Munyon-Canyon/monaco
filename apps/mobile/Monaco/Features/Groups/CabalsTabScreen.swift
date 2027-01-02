import MonacoCore
import SwiftUI

struct CabalsTabScreen: View {
    static let sections: [any CabalsTabSection.Type] = [
        CabalsJoinSlot.self,
        CabalsGridSlot.self,
        CabalsTopSlot.self,
    ]

    let sections: [any CabalsTabSection.Type]
    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @Environment(PortfolioModel.self) private var portfolio: PortfolioModel?
    @Environment(ScreenRefresh.self) private var refresh: ScreenRefresh?
    @State private var store: CabalsTabStore?

    init(sections: [any CabalsTabSection.Type] = Self.sections) {
        self.sections = sections
    }

    var body: some View {
        let live = SectionStack<Void>.live(sections.map { $0.erased })
        Group {
            if live.isEmpty {
                NotMigratedView(screen: "Cabals")
            } else if let store {
                ScrollView {
                    VStack(alignment: .leading, spacing: MonacoTheme.Space.l) {
                        ForEach(Array(live.enumerated()), id: \.offset) { _, section in
                            AnyView(section.body(for: ()))
                        }
                    }
                    .padding(.bottom, MonacoTheme.Space.l)
                }
                .sampleScrollSections()
                .monacoFoldedTitle(CabalsTab.title)
                .environment(store)
                .environment(\.homeVoteNeeds, store.needs)
                .onChange(of: store.content?.tiles.map(\.id)) { _, _ in store.syncOrder() }
                .onChange(of: store.votes.rows, initial: true) { _, _ in
                    store.syncVotes()
                    environment.navigator.tabBadges[.cabals] = store.totalWaiting
                }
                .onChange(of: store.order.failureTick) { _, _ in
                    if let error = store.order.lastError { toasts.show(error) }
                }
                .onChange(of: store.tab.failureTick) { _, _ in
                    guard store.content != nil, let error = store.tab.lastError else { return }
                    toasts.show(error)
                }
            } else {
                ProgressView()
            }
        }
        .task { await start() }
        .onScreenVisibilityChange { visible in
            store?.top.setVisible(visible)
            store?.votes.setVisible(visible)
        }
        .onAppear {
            guard let store, store.content == nil, !store.hasFailed else { return }
            Task { await store.tab.load() }
        }
    }

    private func start() async {
        let store = prepared()
        refresh?.register("cabals-tab") {
            await store.tab.load()
            await store.votes.load()
            await store.top.load()
        }
        async let votes: Void = loadVotes(store)
        async let hints: Void = store.tab.observe(hints: environment.hints)
        async let top: Void = loadTop(store)
        await store.tab.load()
        store.syncOrder()
        _ = await (votes, hints, top)
    }

    private func loadVotes(_ store: CabalsTabStore) async {
        await store.votes.load()
        await store.votes.observe()
    }

    private func loadTop(_ store: CabalsTabStore) async {
        await store.top.load()
        await store.top.observe()
    }

    private func prepared() -> CabalsTabStore {
        if let store { return store }
        let created = CabalsTabStore(api: environment.api, hints: environment.hints, portfolio: portfolio)
        store = created
        return created
    }
}
