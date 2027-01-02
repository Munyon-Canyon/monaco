import MonacoAPI
import MonacoCore
import SwiftUI

enum ProfileTabsSlot: ProfileSection {
    static let isLive = true

    static func body(for context: Void) -> some View {
        OwnProfileTabs()
    }
}

private struct OwnProfileTabs: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(OwnProfileModel.self) private var own: OwnProfileModel?
    @Environment(ScreenRefresh.self) private var refresh: ScreenRefresh?
    @State private var cabals: ProfileCabalsModel?
    @State private var activity: MemberActivityModel?
    @State private var friends: LeaderboardLoader?
    @State private var preparedFor: String?

    var body: some View {
        Group {
            if let own, let card = own.card {
                ProfileTabs(
                    person: ProfilePerson(userID: own.userID, card: card, counts: own.counts), ids: .own,
                    posts: activity, emptyPosts: "Your votes, proposals and replies show here."
                ) {
                    portfolio
                }
            } else {
                Color.clear.frame(height: 0)
            }
        }
        .task(id: environment.viewer?.userID) {
            guard let userID = environment.viewer?.userID else { return }
            let isSame = preparedFor == userID
            let cabalsModel =
                (isSame ? cabals : nil) ?? ProfileCabalsModel(api: environment.api, hints: environment.hints)
            let activityModel =
                (isSame ? activity : nil)
                ?? MemberActivityModel(userID: userID, api: environment.api, hints: environment.hints)
            let friendsModel =
                (isSame ? friends : nil) ?? .friends(api: environment.api, hints: environment.hints)
            preparedFor = userID
            cabals = cabalsModel
            activity = activityModel
            friends = friendsModel
            refresh?.register("profile-cabals") { await cabalsModel.load() }
            refresh?.register("profile-activity") { await activityModel.load() }
            refresh?.register("profile-friends") { await friendsModel.load() }
            await withTaskGroup(of: Void.self) { group in
                group.addTask { await cabalsModel.load() }
                group.addTask { await cabalsModel.observe() }
                group.addTask { await activityModel.load() }
                group.addTask { await activityModel.observe() }
                group.addTask { await friendsModel.load() }
                group.addTask { await friendsModel.observe() }
            }
        }
        .onScreenVisibilityChange {
            cabals?.setVisible($0)
            activity?.setVisible($0)
            friends?.setVisible($0)
        }
    }

    private var portfolio: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
            ProfilePerformance()
            ProfileFriendsRow(loader: friends)
                .padding(.bottom, MonacoTheme.Space.m)
            ProfileCabals(
                state: cabals?.state ?? .loading, prefix: "profile", retry: { Task { await cabals?.load() } }
            ) { row, isLast in
                switch row {
                case .member(let member): ProfileCabalRowView(row: member, isLast: isLast)
                case .invited(let invite): ProfileCabalRowView(invite: invite, isLast: isLast)
                }
            } empty: {
                EmptyState(
                    title: "No cabals yet", actionTitle: "Find a cabal", actionIdentifier: "profile-cabals-find"
                ) {
                    environment.navigator.selectedTab = .cabals
                }
            }
        }
    }
}

private struct ProfilePerformance: View {
    @Environment(PortfolioModel.self) private var portfolio: PortfolioModel?

    var body: some View {
        if portfolio?.summary?.isFirstUse != true {
            VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
                figure.padding(.horizontal, MonacoTheme.Space.gutter)
                MonacoPerformanceChart(
                    model: portfolio?.chart, plot: .pnl, thing: "the chart", identifier: "profile-pnl-chart",
                    statePrefix: "profile-chart", rangePrefix: "profile-range")
            }
        }
    }

    @ViewBuilder private var figure: some View {
        if let portfolio, let micros = portfolio.pnl {
            MonacoProfitFigure(
                title: portfolio.shownRange.profitTitle, micros: micros, returnBps: portfolio.returnBps,
                identifier: "profile-pnl")
        } else {
            switch portfolio?.chart.state ?? .loading {
            case .idle, .loading:
                MonacoFigureSkeleton()
                    .accessibilityLabel("Loading your profit")
                    .accessibilityIdentifier("profile-pnl-loading")
            case .loaded, .failed:
                EmptyView()
            }
        }
    }
}

private struct ProfileFriendsRow: View {
    let loader: LeaderboardLoader?

    private var subtitle: String {
        switch loader?.phase ?? .loading {
        case .loading: " "
        case .empty: "Follow people to compare"
        case .failed: "Couldn't load your place"
        case .loaded: loader?.friendsPlace?.text ?? "See who is ahead"
        }
    }

    var body: some View {
        NavigationLink(value: AnyAppRoute(FriendsRaceRoute())) {
            MonacoRow(title: FriendsRaceCopy.title, subtitle: subtitle, chevron: true, isLast: true) {
                MonacoDome {
                    Image(systemName: "trophy.fill").font(MonacoTheme.Typo.headline)
                }
            }
        }
        .buttonStyle(.monacoRow)
        .accessibilityIdentifier("profile-friends-row")
    }
}
