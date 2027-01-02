import MonacoAPI
import MonacoCore
import SwiftUI

enum UserProfileTabsSlot: UserProfileSection {
    static let isLive = true

    static func isVisible(phase: UserProfileModel.Phase?, blockedByMe: Bool) -> Bool {
        phase == .loaded && !blockedByMe
    }

    static func body(for context: UserProfileContext) -> some View {
        UserProfileTabs(userID: context.userID)
    }
}

private struct UserProfileTabs: View {
    let userID: String

    @Environment(AppEnvironment.self) private var environment
    @Environment(ScreenRefresh.self) private var refresh: ScreenRefresh?
    @Environment(UserProfileModel.self) private var profile: UserProfileModel?
    @Environment(UserCabalsModel.self) private var cabals: UserCabalsModel?
    @State private var activity: MemberActivityModel?

    var body: some View {
        if let profile, UserProfileTabsSlot.isVisible(phase: profile.phase, blockedByMe: profile.blockedByMe) {
            ProfileTabs(
                person: ProfilePerson(profile), ids: .other, posts: activity, emptyPosts: nil
            ) {
                portfolio(profile)
            }
            .task(id: userID) {
                let activityModel = activity ?? MemberActivityModel(userID: userID, api: environment.api)
                activity = activityModel
                refresh?.register("user-profile-tabs") { await activityModel.load() }
                await activityModel.load()
            }
        }
    }

    private func portfolio(_ profile: UserProfileModel) -> some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.l) {
            switch profile.performance {
            case .figure(let pnlMicros, let returnBps):
                MonacoProfitFigure(
                    title: LeaderboardRange.oneMonth.profitTitle, micros: pnlMicros, returnBps: returnBps,
                    identifier: "user-profile-pnl"
                )
                .padding(.horizontal, MonacoTheme.Space.gutter)
            case .hidden:
                EmptyState(
                    title: UserProfileCopy.privateTitle, message: UserProfileCopy.privateMessage,
                    systemImage: MonacoIcon.lock.symbol
                )
                .frame(maxWidth: .infinity)
                .accessibilityIdentifier("user-profile-private")
            case .unavailable, nil:
                EmptyView()
            }
            ProfileCabals(
                state: cabals?.state ?? .loading, prefix: "user-profile", retry: { Task { await cabals?.load() } }
            ) { row, isLast in
                ProfileCabalRowView(userCabal: row, isLast: isLast)
            } empty: {
                EmptyState(title: "Not in a cabal yet.")
                    .accessibilityIdentifier("user-profile-cabals-empty")
            }
        }
    }
}
