import MonacoCore
import SwiftUI

enum FriendsRaceCopy {
    static let title = "You and friends"
}

nonisolated struct FriendsRaceRoute: AppRoute {
    @MainActor func destination() -> FriendsRaceScreen {
        FriendsRaceScreen()
    }
}

struct FriendsRaceScreen: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @Environment(\.hostMainTab) private var hostMainTab
    @State private var loader: LeaderboardLoader?

    private var tab: MainTab { hostMainTab ?? environment.navigator.selectedTab }

    var body: some View {
        ScrollView {
            VStack(spacing: MonacoTheme.Space.sm) {
                MonacoSegmented(
                    LeaderboardRange.homePeriods, selection: range,
                    accessibilityName: \.accessibilityName, identifier: { "friends-race-range-\($0.rawValue)" },
                    label: \.label
                )
                .padding(.horizontal, MonacoTheme.Space.gutter)
                content
            }
            .padding(.vertical, MonacoTheme.Space.s)
        }
        .refreshable { await loader?.reload() }
        .monacoCanvas()
        .navigationTitle(FriendsRaceCopy.title)
        .navigationBarTitleDisplayMode(.large)
        .monacoTabBarHidden()
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                MonacoGlassButton(
                    icon: .share, accessibilityLabel: "Share your return", style: .quiet, placement: .toolbar
                ) {
                    ShareCardLauncher.shareMe(navigator: environment.navigator, in: tab)
                }
                .accessibilityIdentifier("profile-share-button")
            }
        }
        .task {
            let loader = self.loader ?? .friends(api: environment.api, hints: environment.hints)
            self.loader = loader
            await loader.load()
            await loader.observe()
        }
        .onScreenVisibilityChange { loader?.setVisible($0) }
        .onChange(of: loader?.toast) { _, message in
            guard let message else { return }
            toasts.current = MonacoToast(message: message)
            loader?.dismissToast()
        }
    }

    private var range: Binding<LeaderboardRange> {
        Binding(get: { loader?.range ?? .oneMonth }, set: { loader?.select(range: $0) })
    }

    @ViewBuilder private var content: some View {
        switch loader?.phase ?? .loading {
        case .loading:
            MonacoRowSkeleton(rows: 5, markShape: .circle)
                .accessibilityElement(children: .ignore)
                .accessibilityLabel("Loading you and friends")
                .accessibilityIdentifier("friends-race-loading")
        case .empty:
            EmptyState(
                title: "No one to race yet", message: "Follow people to see how you compare.",
                actionTitle: "Find friends", actionIdentifier: "friends-race-find", systemImage: "person.2"
            ) {
                environment.navigator.open(FriendsRoute(), in: tab)
            }
            .accessibilityIdentifier("friends-race-empty")
        case .failed:
            EmptyState.loadFailed(identifier: "friends-race-error") { loader?.retry() }
        case .loaded:
            if let loader { rows(loader) }
        }
    }

    private func rows(_ loader: LeaderboardLoader) -> some View {
        LazyVStack(spacing: 0) {
            ForEach(loader.rows) { row in
                FriendsRaceRow(row: row)
                    .onAppear {
                        guard loader.hasMore, row.id == loader.rows.last?.id else { return }
                        Task { await loader.loadMore() }
                    }
            }
            if loader.isLoadingMore { MonacoRowSkeleton(rows: 1, markShape: .circle) }
            if let me = loader.pinnedMe { FriendsRaceRow(row: me) }
        }
    }
}

private struct FriendsRaceRow: View {
    let row: LeaderboardRowView

    var body: some View {
        NavigationLink(
            value: AnyAppRoute(
                UserProfileRoute(
                    userID: row.id,
                    preview: UserPreview(displayName: row.name, handle: row.handle, photoURL: row.pictureURL)))
        ) {
            RankedRow(
                rank: .place(row.rank), name: row.isViewer ? "You" : row.name, isYou: false, subtitle: "",
                figure: profit, detail: percent,
                isYouBand: row.isViewer, detailColor: color
            ) {
                MonacoAvatar(photoURL: row.pictureURL, displayName: row.name, size: .row, seed: row.id)
            }
            .monacoPrivate()
        }
        .buttonStyle(.monacoRow)
        .accessibilityIdentifier("friends-race-row-\(row.id)")
    }

    private var profit: String {
        let figure = HomeFigureCopy.profit(micros: row.pnlMicros)
        return figure.whole + figure.cents
    }

    private var percent: String {
        row.returnBps.map { PercentFormatter.format(basisPoints: $0, signed: true, fractionDigits: 1) } ?? "\u{2014}"
    }

    private var color: Color {
        guard let bps = row.returnBps, bps != 0 else { return MonacoTheme.secondaryText }
        return bps > 0 ? MonacoTheme.profit : MonacoTheme.loss
    }
}
