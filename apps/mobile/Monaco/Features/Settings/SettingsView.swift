import MonacoAPI
import MonacoCore
import SwiftUI

enum SettingsRow: CaseIterable, Identifiable {
    case notifications, privacy, cash, withdraw, activity, findFriends, inviteFriends, contactSupport, signOut
    case viewAsOthers, blockedPeople, advanced, signOutEverywhere, deleteAccount

    static let groups: [[SettingsRow]] = [
        [.notifications, .privacy], [.cash, .withdraw, .activity],
        [.findFriends, .inviteFriends, .contactSupport, .signOut],
    ]
    static let privacyGroups: [[SettingsRow]] = [
        [.viewAsOthers, .blockedPeople], [.advanced, .signOutEverywhere], [.deleteAccount],
    ]

    var id: Self { self }

    var title: String {
        switch self {
        case .notifications: "Notifications"
        case .privacy: "Privacy"
        case .cash: "Cash"
        case .withdraw: "Withdraw"
        case .activity: "History"
        case .findFriends: "Find friends"
        case .inviteFriends: "Invite friends"
        case .contactSupport: "Get help"
        case .signOut: "Sign out"
        case .viewAsOthers: "View as others"
        case .blockedPeople: "Blocked people"
        case .advanced: "Block explorers"
        case .signOutEverywhere: "Sign out of all devices"
        case .deleteAccount: "Delete account"
        }
    }

    var systemImage: String {
        switch self {
        case .notifications: "bell.fill"
        case .privacy: "hand.raised.fill"
        case .cash: MonacoIcon.card.symbol
        case .withdraw: "arrow.up.right"
        case .activity: MonacoIcon.clock.symbol
        case .findFriends: "person.2.fill"
        case .inviteFriends: MonacoIcon.invite.symbol
        case .contactSupport: "envelope.fill"
        case .signOut: "rectangle.portrait.and.arrow.right"
        case .viewAsOthers: MonacoIcon.eye.symbol
        case .blockedPeople: "nosign"
        case .advanced: MonacoIcon.link.symbol
        case .signOutEverywhere: "iphone.slash"
        case .deleteAccount: MonacoIcon.trash.symbol
        }
    }

    var identifier: String {
        switch self {
        case .notifications: "settings-notifications"
        case .privacy: "settings-privacy"
        case .cash: "settings-cash"
        case .withdraw: "settings-withdraw"
        case .activity: "settings-activity"
        case .findFriends: "profile-find-friends"
        case .inviteFriends: "profile-invite-row"
        case .contactSupport: "settings-contact-support"
        case .signOut: "profileSignOutButton"
        case .viewAsOthers: "profile-view-as-others"
        case .blockedPeople: "settings-blocked-people"
        case .advanced: "settings-advanced"
        case .signOutEverywhere: "settings-sign-out-everywhere"
        case .deleteAccount: "settings-delete-account"
        }
    }
}

enum SettingsCopy {
    static let supportEmail = "support@monacolabs.xyz"
    static let supportURL = URL(string: "mailto:\(supportEmail)?subject=Monaco%20support") ?? URL(fileURLWithPath: "/")
    static let signOut = "Sign out"
    static let signOutTitle = "Sign out of Monaco?"
    static let signOutMessage =
        "You can sign back in with your existing account. This does not withdraw funds or leave your cabals."
    static let stayLabel = "Stay signed in"
    static let yourProfile = "Your profile"
    static let saving = "Saving…"
    static let errorTitle = "Couldn't load this view"
    static let errorMessage =
        "Your existing information hasn't been changed. Try again when your connection is available."
    static let signOutEverywhere = "Sign out of all devices"
    static let signOutEverywhereTitle = "Sign out of all devices?"
    static let signOutEverywhereMessage =
        "This ends every session on your account, including a lost phone. "
        + "You can sign back in with your existing account. This does not withdraw funds or leave your cabals."

    static func version(info: [String: Any]) -> String {
        let release = info["CFBundleShortVersionString"] as? String ?? ""
        let build = info["CFBundleVersion"] as? String ?? ""
        return "Monaco \(release) (\(build))"
    }
}

enum SettingsScreenState: Equatable {
    case ready, saving, error, signOut, signOutEverywhere, privacy, notifications

    static func from(words: [String]) -> SettingsScreenState {
        if words.contains("saving") { return .saving }
        if words.contains("error") { return .error }
        if words.contains("signOutEverywhere") { return .signOutEverywhere }
        if words.contains("signOut") { return .signOut }
        if words.contains("privacy") { return .privacy }
        if words.contains("categories") { return .notifications }
        return .ready
    }
}

struct SettingsView: View {
    @Environment(AppEnvironment.self) private var environment
    @State private var own: OwnProfileModel?

    var body: some View {
        SettingsList(
            authorization: LiveNotificationAuthorizing(),
            signOut: { await environment.signOut() },
            person: own?.card, handle: environment.viewer?.handle, seed: environment.viewer?.userID ?? "",
            cashMicros: environment.balance.balance?.availableMicros,
            open: { route in environment.navigator.open(route, in: environment.navigator.selectedTab) }
        )
        .task(id: environment.viewer?.userID) {
            guard let userID = environment.viewer?.userID else { return }
            let kept = own.flatMap { $0.userID == userID ? $0 : nil }
            let model =
                kept ?? OwnProfileModel(api: environment.api, hints: environment.hints, viewerID: userID)
            own = model
            if model.phase != .loaded { await model.load() }
            await model.observe()
        }
        .task { await environment.balance.loadIfNeeded() }
        .onScreenVisibilityChange { visible in
            own?.setVisible(visible)
            if visible, own?.phase == .loaded { Task { await own?.load() } }
        }
    }
}

struct SettingsList: View {
    let authorization: any NotificationAuthorizing
    let signOut: () async -> Void
    let person: OwnProfileCard?
    let handle: String?
    let seed: String
    let cashMicros: Int64?
    let open: (any AppRoute) -> Void

    private static let faceSize: CGFloat = 64

    @Environment(\.openURL) private var openURL
    @Environment(\.scenePhase) private var scenePhase
    @State private var status: PushAuthorization?
    @State private var phase: SettingsScreenState

    init(
        authorization: any NotificationAuthorizing,
        signOut: @escaping () async -> Void = {},
        state: SettingsScreenState = .ready,
        person: OwnProfileCard? = nil,
        handle: String? = nil,
        seed: String = "",
        cashMicros: Int64? = nil,
        open: @escaping (any AppRoute) -> Void
    ) {
        self.authorization = authorization
        self.signOut = signOut
        self.person = person
        self.handle = handle
        self.seed = seed
        self.cashMicros = cashMicros
        self.open = open
        _phase = State(initialValue: state)
    }

    var body: some View {
        ScrollView {
            content
        }
        .monacoCanvas()
        .navigationTitle("Settings")
        .navigationBarTitleDisplayMode(.inline)
        .safeAreaInset(edge: .bottom) {
            if phase == .saving {
                MonacoNotice(.info, message: SettingsCopy.saving)
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                    .padding(.bottom, MonacoTheme.Space.s)
                    .accessibilityIdentifier("settings-saving")
            }
        }
        .onAppear { Task { await readNotifications() } }
        .onChange(of: scenePhase) { _, newPhase in
            if newPhase == .active { Task { await readNotifications() } }
        }
    }

    @ViewBuilder private var content: some View {
        switch phase {
        case .error:
            EmptyState(
                title: SettingsCopy.errorTitle,
                message: SettingsCopy.errorMessage,
                actionTitle: "Try again",
                actionIdentifier: "settings-retry",
                systemImage: MonacoIcon.offline.symbol,
                action: { phase = .ready }
            )
        case .signOut:
            SettingsConfirmPanel(
                title: SettingsCopy.signOutTitle, message: SettingsCopy.signOutMessage,
                confirm: SettingsCopy.signOut, identifier: "profile-sign-out", stay: { phase = .ready },
                action: signOut)
        case .ready, .saving, .signOutEverywhere, .privacy, .notifications:
            sections
        }
    }

    private var sections: some View {
        VStack(spacing: MonacoTheme.Space.section) {
            me
            ForEach(SettingsRow.groups, id: \.self) { group in
                MonacoMenuGroup {
                    ForEach(group) { row in
                        Button {
                            tap(row)
                        } label: {
                            label(for: row)
                        }
                        .buttonStyle(.monacoRow)
                        .accessibilityIdentifier(row.identifier)
                    }
                }
            }
            Text(SettingsCopy.version(info: Bundle.main.infoDictionary ?? [:]))
                .font(MonacoTheme.Typo.caption)
                .foregroundStyle(MonacoTheme.muted)
                .multilineTextAlignment(.center)
                .accessibilityIdentifier("settings-version")
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .padding(.vertical, MonacoTheme.Space.s)
    }

    private var me: some View {
        Button {
            open(EditProfileRoute())
        } label: {
            HStack(spacing: MonacoTheme.Space.sm) {
                MonacoAvatar(
                    photoURL: person?.photoURL?.absoluteString, displayName: person?.displayName ?? "",
                    size: Self.faceSize, seed: seed)
                VStack(alignment: .leading, spacing: 0) {
                    Text(person?.displayName ?? SettingsCopy.yourProfile)
                        .font(MonacoTheme.Typo.title)
                        .foregroundStyle(MonacoTheme.primaryText)
                        .lineLimit(2)
                    if let handle = person?.handle ?? handle {
                        Text("@\(handle)")
                            .font(MonacoTheme.Typo.subhead)
                            .foregroundStyle(MonacoTheme.secondaryText)
                    }
                }
                .monacoPrivate()
                .frame(maxWidth: .infinity, alignment: .leading)
                MonacoRowChevron()
            }
            .padding(.horizontal, MonacoTheme.Space.xs)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .combine)
        .accessibilityHint("Edit profile")
        .accessibilityIdentifier("settings-edit-profile")
    }

    @ViewBuilder private func label(for row: SettingsRow) -> some View {
        switch row {
        case .notifications:
            MonacoMenuRow(
                title: row.title, systemImage: row.systemImage,
                value: status.map { $0 == .authorized ? "On" : "Off" })
        case .cash:
            MonacoMenuRow(
                title: row.title, systemImage: row.systemImage,
                value: cashMicros.map { UsdAmountFormatter.format(flooredMicros: $0) }, isPrivate: true)
        default:
            MonacoMenuRow(title: row.title, systemImage: row.systemImage)
        }
    }

    private func tap(_ row: SettingsRow) {
        switch row {
        case .notifications: open(NotificationSettingsRoute())
        case .privacy: open(PrivacySettingsRoute())
        case .cash: open(BalancesRoute())
        case .withdraw: open(WithdrawRoute())
        case .activity: open(AccountActivityRoute())
        case .findFriends: open(FriendsRoute())
        case .inviteFriends: open(InviteRoute())
        case .contactSupport: openURL(SettingsCopy.supportURL)
        case .signOut: phase = .signOut
        case .viewAsOthers, .blockedPeople, .advanced, .signOutEverywhere, .deleteAccount: break
        }
    }

    private func readNotifications() async {
        status = await authorization.status()
    }
}

#if DEBUG
private struct FixedAuthorization: NotificationAuthorizing {
    let current: PushAuthorization

    func status() async -> PushAuthorization { current }

    func request() async -> Bool { current == .authorized }
}

#Preview {
    NavigationStack {
        SettingsList(authorization: FixedAuthorization(current: .authorized)) { _ in }
    }
}

final class SettingsSampleHarnessEntry: SampleHarnessEntry {
    @MainActor
    override class func root(arguments: [String], auth _: PrivyAuthService) -> AnyView? {
        guard let flag = arguments.firstIndex(of: "-settingsHarness") else { return nil }
        let words = arguments.dropFirst(flag + 1).prefix(2)
        return AnyView(
            SettingsHarnessScreen(
                authorized: words.contains("on"), state: SettingsScreenState.from(words: Array(words))))
    }
}

private struct SettingsHarnessScreen: View {
    let authorized: Bool
    let state: SettingsScreenState
    @State private var path: [AnyAppRoute] = []
    @State private var preferences = NotificationPreferencesModel.preview()

    private var authorization: FixedAuthorization {
        FixedAuthorization(current: authorized ? .authorized : .denied)
    }

    var body: some View {
        NavigationStack(path: $path) {
            root.navigationDestination(for: AnyAppRoute.self) { $0.destination() }
        }
    }

    @ViewBuilder private var root: some View {
        switch state {
        case .notifications:
            NotificationSettingsList(
                authorization: authorization, register: {}, preferences: preferences, showError: { _ in })
        case .privacy, .signOutEverywhere:
            PrivacySettingsList(
                viewerID: "sample-me", isConfirming: state == .signOutEverywhere, signOutEverywhere: { true },
                showError: { _ in }, open: { path.append(AnyAppRoute($0)) })
        case .ready, .saving, .error, .signOut:
            SettingsList(
                authorization: authorization, state: state,
                person: OwnProfileCard(
                    displayName: "Logan", handle: "logan", identityLine: "", bio: nil, photoURL: nil),
                seed: "sample-me", cashMicros: 500_000_000
            ) {
                path.append(AnyAppRoute($0))
            }
        }
    }
}
#endif
