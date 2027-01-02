import MonacoCore
import SwiftUI

nonisolated enum FollowListKind: String, CaseIterable, Hashable, Sendable {
    case followers
    case following
}

nonisolated struct FollowListRoute: AppRoute {
    let userID: String
    let name: String
    let kind: FollowListKind

    @MainActor func destination() -> FollowListView {
        FollowListView(userID: userID, name: name, kind: kind)
    }
}

struct FollowListView: View {
    let userID: String
    let name: String
    @State var kind: FollowListKind

    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @State private var model: UserProfileModel?
    @State private var hasLoaded = false

    private static func title(_ kind: FollowListKind) -> String {
        switch kind {
        case .followers: "Followers"
        case .following: "Following"
        }
    }

    private var emptyTitle: String {
        switch kind {
        case .followers: "No followers yet"
        case .following: "Not following anyone yet"
        }
    }

    private var isOwnFollowing: Bool {
        kind == .following && userID == environment.viewer?.userID
    }

    private var emptyMessage: String? { isOwnFollowing ? "Find people you know." : nil }

    private var findFriends: AnyAppRoute? { isOwnFollowing ? AnyAppRoute(FriendsRoute()) : nil }

    var body: some View {
        ScrollView { content }
            .refreshable { await reload() }
            .safeAreaInset(edge: .top, spacing: 0) {
                MonacoUnderlineTabs(
                    FollowListKind.allCases, selection: $kind,
                    identifier: { "follow-list-tab-\($0.rawValue)" }, label: Self.title
                )
                .monacoUnderlineTabsPinned()
            }
            .monacoCanvas()
            .navigationTitle(name)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .principal) {
                    Text(name)
                        .font(MonacoTheme.Typo.headline)
                        .foregroundStyle(MonacoTheme.primaryText)
                        .lineLimit(1)
                        .monacoPrivate()
                }
            }
            .monacoTabBarHidden()
            .task(id: kind) {
                let model = prepared()
                if needsFirstLoad(model) { await reload() }
                hasLoaded = true
            }
            .onAppear {
                guard hasLoaded, !isLoadingMore else { return }
                Task { await refresh() }
            }
            .onChange(of: model?.toastTick) {
                if let error = model?.lastError { toasts.show(error) }
            }
    }

    @ViewBuilder private var content: some View {
        switch phase {
        case .loading:
            MonacoRowSkeleton(rows: 3, markShape: .circle)
                .accessibilityElement(children: .ignore)
                .accessibilityLabel("Loading \(Self.title(kind))")
                .accessibilityIdentifier("follow-list-loading")
        case .empty:
            VStack(spacing: MonacoTheme.Space.m) {
                EmptyState(title: emptyTitle, message: emptyMessage, isOnlyContent: true)
                if let findFriends {
                    NavigationLink("Find friends", value: findFriends)
                        .buttonStyle(.monacoSecondary)
                        .accessibilityIdentifier("follow-list-find-friends")
                }
            }
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("follow-list-empty")
        case .failed:
            MonacoErrorRow(thing: "this list", identifier: "follow-list-error") {
                Task { await reload() }
            }
        case .loaded:
            list
        }
    }

    private var list: some View {
        let rows = people
        let loadingMore = isLoadingMore
        return MonacoGroupedList {
            LazyVStack(spacing: 0) {
                ForEach(rows) { user in
                    FollowListPersonRow(
                        user: user,
                        isViewer: user.id == environment.viewer?.userID,
                        isLast: user.id == rows.last?.id && !loadingMore && !canRetryPage,
                        isToggling: model?.isToggling(user.id) == true
                    ) {
                        Task { await toggle(user) }
                    }
                    .onAppear {
                        guard user.id == rows.last?.id else { return }
                        Task { await loadMore() }
                    }
                }
                if canRetryPage {
                    MonacoErrorRow(thing: "more people", identifier: "follow-list-page-error") {
                        Task { await retry() }
                    }
                }
            }
            if loadingMore {
                MonacoRowSkeleton(rows: 1, markShape: .circle)
            }
        }
        .padding(.top, MonacoTheme.Space.sm)
    }

    private var phase: UserProfileModel.ListPhase {
        guard let model else { return .loading }
        switch kind {
        case .followers: return model.followersPhase
        case .following: return model.followingPhase
        }
    }

    private var people: [FollowListUser] {
        guard let model else { return [] }
        switch kind {
        case .followers: return model.followerRows
        case .following: return model.followingRows
        }
    }

    private var isLoadingMore: Bool {
        switch kind {
        case .followers: model?.followersLoadingMore == true
        case .following: model?.followingLoadingMore == true
        }
    }

    private var canRetryPage: Bool {
        switch kind {
        case .followers: model?.followersPageFailed == true
        case .following: model?.followingPageFailed == true
        }
    }

    private func needsFirstLoad(_ model: UserProfileModel) -> Bool {
        switch kind {
        case .followers: [.loading, .failed].contains(model.followersPhase) && model.followerRows.isEmpty
        case .following: [.loading, .failed].contains(model.followingPhase) && model.followingRows.isEmpty
        }
    }

    private func prepared() -> UserProfileModel {
        if let model, model.userID == userID { return model }
        let created = UserProfileModel(userID: userID, api: environment.api)
        model = created
        return created
    }

    private func reload() async {
        guard let model else { return }
        switch kind {
        case .followers: await model.loadFollowers()
        case .following: await model.loadFollowing()
        }
    }

    private func refresh() async {
        guard let model else { return }
        switch kind {
        case .followers: await model.refreshFollowers()
        case .following: await model.refreshFollowing()
        }
    }

    private func retry() async {
        guard let model else { return }
        switch kind {
        case .followers: await model.retryFollowers()
        case .following: await model.retryFollowing()
        }
    }

    private func loadMore() async {
        guard let model else { return }
        switch kind {
        case .followers: await model.loadMoreFollowers()
        case .following: await model.loadMoreFollowing()
        }
    }

    private func toggle(_ user: FollowListUser) async {
        guard let model else { return }
        if user.followedByMe {
            await model.unfollow(userID: user.id)
        } else {
            await model.follow(userID: user.id)
        }
    }
}

private struct FollowListPersonRow: View {
    let user: FollowListUser
    let isViewer: Bool
    let isLast: Bool
    let isToggling: Bool
    let toggle: () -> Void

    var body: some View {
        FriendsPersonRow(
            person: FriendsPerson(user),
            title: isViewer ? "You" : nil,
            accessory: isViewer
                ? .plain
                : .follow(isBusy: isToggling, identifier: "follow-list-follow-\(user.id)", action: toggle),
            chevron: false,
            isLast: isLast
        )
        .accessibilityIdentifier("follow-list-open-\(user.id)")
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("follow-list-row-\(user.id)")
    }
}
