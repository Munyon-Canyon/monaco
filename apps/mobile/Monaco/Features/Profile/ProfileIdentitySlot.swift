import MonacoCore
import SwiftUI

extension ProfilePerson {
    init(userID: String, card: OwnProfileCard, counts: OwnProfileCounts?) {
        self.init(
            userID: userID, name: card.displayName, handle: card.handle, photoURL: card.photoURL?.absoluteString,
            bio: card.bio, followers: counts?.followers, following: counts?.following)
    }
}

enum ProfileIdentitySlot: ProfileSection {
    static let isLive = true

    static func body(for context: Void) -> some View {
        OwnProfileIdentity()
    }
}

private struct OwnProfileIdentity: View {
    @EnvironmentObject private var auth: PrivyAuthService
    @Environment(ToastCenter.self) private var toasts
    @Environment(OwnProfileModel.self) private var own: OwnProfileModel?
    @Environment(\.profilePresets) private var presets

    var body: some View {
        if let own, let card = own.card {
            VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
                ProfileIdentity(
                    person: ProfilePerson(userID: own.userID, card: card, counts: own.counts), ids: .own
                ) {
                    ProfilePhotoPicker(
                        auth: auth, size: ProfileIdentityMetrics.photo, accessibilityID: "profile-photo-edit",
                        badge: .hidden, initiallyOpen: presets.showsFacePicker
                    ) {
                        toasts.current = $0
                        if $0.isSuccess { Task { await own.load() } }
                    }
                } action: {
                    NavigationLink("Edit", value: AnyAppRoute(EditProfileRoute()))
                        .buttonStyle(.monacoCompact)
                        .accessibilityLabel("Edit profile")
                        .accessibilityIdentifier("profile-edit-button")
                }
                OnboardingNudgeBanner()
            }
        }
    }
}
