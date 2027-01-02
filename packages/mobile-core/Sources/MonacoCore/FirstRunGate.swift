import Foundation

public enum AccountRestriction: Equatable, Sendable {
    case banned
}

public enum FirstRunDestination: Equatable, Sendable {
    case session
    case restricted(AccountRestriction)
    case newAccount
    case handle
    case phone
    case socials
    case findFriends
    case notifications
    case app(restricted: Bool)
}

public enum FirstRunGate {
    public static func contactsPromptSeenKey(userID: String) -> String {
        "contactsPromptSeen.\(userID)"
    }

    public static func contactsPromptSeen(userID: String, in defaults: UserDefaults = .standard) -> Bool {
        defaults.bool(forKey: contactsPromptSeenKey(userID: userID))
    }

    public static func markContactsPromptSeen(userID: String, in defaults: UserDefaults = .standard) {
        defaults.set(true, forKey: contactsPromptSeenKey(userID: userID))
    }

    public static func newAccountConfirmedKey(userID: String) -> String {
        "newAccountConfirmed.\(userID)"
    }

    public static func newAccountConfirmed(userID: String, in defaults: UserDefaults = .standard) -> Bool {
        defaults.bool(forKey: newAccountConfirmedKey(userID: userID))
    }

    public static func markNewAccountConfirmed(userID: String, in defaults: UserDefaults = .standard) {
        defaults.set(true, forKey: newAccountConfirmedKey(userID: userID))
    }

    public static func pushStepPendingKey(userID: String) -> String {
        "pushStepPending.\(userID)"
    }

    public static func pushStepPending(userID: String, in defaults: UserDefaults = .standard) -> Bool {
        defaults.bool(forKey: pushStepPendingKey(userID: userID))
    }

    public static func setPushStepPending(_ isPending: Bool, userID: String, in defaults: UserDefaults = .standard) {
        defaults.set(isPending, forKey: pushStepPendingKey(userID: userID))
    }

    public static func destination(
        for profile: SessionProfile?, onboardingCursor: OnboardingCursor, contactsPromptSeen: Bool = true,
        connectX: Bool = true, newAccountConfirmed: Bool = true, pushStepPending: Bool = false
    ) -> FirstRunDestination {
        let onboardingCursor = connectX || onboardingCursor != .socials ? onboardingCursor : .finished
        let next = route(for: profile, onboardingCursor: onboardingCursor, newAccountConfirmed: newAccountConfirmed)
        guard case .app(let isRestricted) = next else { return next }
        if onboardingCursor == .finished, profile?.phoneLinked == true, !contactsPromptSeen { return .findFriends }
        return pushStepPending && !isRestricted ? .notifications : next
    }

    private static func route(
        for profile: SessionProfile?, onboardingCursor: OnboardingCursor, newAccountConfirmed: Bool
    ) -> FirstRunDestination {
        guard let profile else { return .session }
        if profile.accountStatus == .banned { return .restricted(.banned) }
        if profile.accountStatus == .suspended { return .app(restricted: true) }
        if profile.handle == nil { return newAccountConfirmed ? .handle : .newAccount }
        if profile.authState == .created { return .phone }
        if onboardingCursor == .socials,
            profile.authState == .awaitingSocials || profile.authState == .awaitingPhone
        {
            return .socials
        }
        return .app(restricted: false)
    }
}
