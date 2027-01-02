import MonacoCore
import SwiftUI

enum UserProfileHeaderSlot: UserProfileSection {
    static let isLive = true

    static func body(for context: UserProfileContext) -> some View {
        UserProfileHeader(context: context)
    }
}

enum UserProfileCopy {
    static let ownNotice = "This is how your profile appears to others. Your account balances stay private."
    static let blockedNotice = "You blocked this member. They can't follow you, and you won't see their messages."
    static let privateTitle = "Performance is private"
    static let privateMessage = "Following does not reveal private balances or conversations."
    static let notFoundTitle = "Profile not found"
    static let notFoundMessage = "This profile isn't available."
}

extension ProfilePerson {
    init(_ model: UserProfileModel) {
        let handle = model.handle
        self.init(
            userID: model.userID,
            name: model.displayName.isEmpty ? (handle.isEmpty ? "Member" : handle) : model.displayName,
            handle: handle, photoURL: model.photoURL, bio: model.bio, followers: model.followerCount,
            following: model.followingCount)
    }
}

private struct UserProfileHeader: View {
    let context: UserProfileContext
    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @Environment(UserProfileModel.self) private var model: UserProfileModel?

    private var userID: String { context.userID }
    private var isViewer: Bool { userID == environment.viewer?.userID }

    var body: some View {
        content
            .frame(maxWidth: .infinity)
            .onChange(of: model?.toastTick) {
                if let error = model?.lastError { toasts.show(error) }
            }
    }

    @ViewBuilder private var content: some View {
        switch model?.phase ?? .loading {
        case .idle, .loading:
            loading
        case .unavailable:
            EmptyState(
                title: UserProfileCopy.notFoundTitle, message: UserProfileCopy.notFoundMessage,
                actionTitle: "Find people", actionIdentifier: "user-profile-find-people", systemImage: "person"
            ) {
                environment.navigator.open(FriendsRoute(), in: environment.navigator.selectedTab)
            }
            .accessibilityIdentifier("user-profile-unavailable")
        case .failed:
            EmptyState.loadFailed(identifier: "user-profile-error") { Task { await model?.load() } }
        case .loaded:
            if let model { loaded(model) }
        }
    }

    private var loading: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.l) {
            if let preview = context.preview {
                identity(
                    ProfilePerson(
                        userID: userID, name: preview.displayName, handle: preview.handle, photoURL: preview.photoURL)
                ) {
                    EmptyView()
                }
                .accessibilityIdentifier("user-profile-loading")
            } else {
                ProfileIdentitySkeleton(
                    userID: userID, label: "Loading profile", identifier: "user-profile-loading")
            }
            MonacoRowSkeleton(rows: 3).accessibilityHidden(true)
        }
    }

    private func loaded(_ model: UserProfileModel) -> some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
            identity(ProfilePerson(model)) {
                if !isViewer { action(model) }
            }
            if isViewer {
                MonacoNotice(.info, message: UserProfileCopy.ownNotice)
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                    .accessibilityIdentifier("user-profile-own-notice")
            } else if model.blockedByMe {
                MonacoNotice(.info, message: UserProfileCopy.blockedNotice)
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                    .accessibilityIdentifier("user-profile-blocked-notice")
            }
        }
    }

    private func identity(
        _ person: ProfilePerson, @ViewBuilder action: () -> some View
    ) -> some View {
        ProfileIdentity(person: person, ids: .other) {
            MonacoAvatar(
                photoURL: person.photoURL, displayName: person.name, size: ProfileIdentityMetrics.photo,
                seed: person.userID
            )
            .accessibilityElement(children: .ignore)
            .accessibilityLabel("Photo of \(person.name)")
            .accessibilityAddTraits(.isImage)
        } action: {
            action()
        }
    }

    @ViewBuilder private func action(_ model: UserProfileModel) -> some View {
        if model.blockedByMe {
            Button("Unblock") {
                Task {
                    let flow = Flow20aReportBlockModel(api: environment.api, hints: environment.hints)
                    await UserProfileBlockRunner.run(false, flow: flow, model: model, toasts: toasts)
                }
            }
            .buttonStyle(.monacoCompact)
            .accessibilityIdentifier("user-profile-unblock-button")
        } else {
            FollowToggle(
                isFollowing: model.followedByMe, isBusy: model.isToggling(userID),
                action: {
                    Task {
                        if model.followedByMe {
                            await model.unfollow(userID: userID)
                        } else {
                            await model.follow(userID: userID)
                        }
                    }
                }, identifier: "user-profile-follow")
        }
    }
}
