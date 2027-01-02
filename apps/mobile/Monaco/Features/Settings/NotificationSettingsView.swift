import MonacoAPI
import MonacoCore
import SwiftUI
import UIKit

nonisolated struct NotificationSettingsRoute: AppRoute {
    @MainActor func destination() -> some View {
        NotificationSettingsView()
    }
}

struct NotificationSettingsView: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @State private var preferences: NotificationPreferencesModel?

    var body: some View {
        NotificationSettingsList(
            authorization: LiveNotificationAuthorizing(), register: environment.registerForPush,
            preferences: preferences, showError: { toasts.show($0) }
        )
        .onAppear {
            if preferences == nil { preferences = NotificationPreferencesModel(api: environment.api) }
        }
    }
}

struct NotificationSettingsList: View {
    let authorization: any NotificationAuthorizing
    let register: () -> Void
    let preferences: NotificationPreferencesModel?
    let showError: (APIError) -> Void

    @Environment(\.openURL) private var openURL
    @Environment(\.scenePhase) private var scenePhase
    @State private var status: PushAuthorization?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
                if let status, status != .authorized {
                    MonacoStatusRow(
                        icon: .bell, title: "Notifications are off",
                        detail: status == .denied
                            ? "Turn them on in iPhone Settings" : "Turn them on to hear about votes",
                        actionTitle: "Turn on", actionIdentifier: "settings-notifications-turn-on"
                    ) {
                        Task { await turnOn() }
                    }
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                }
                choices
                if status == .authorized {
                    Button("Open iPhone Settings", action: openPhoneSettings)
                        .buttonStyle(.monacoText)
                        .padding(.horizontal, MonacoTheme.Space.gutter)
                        .accessibilityIdentifier("settings-notifications-phone")
                }
            }
            .padding(.vertical, MonacoTheme.Space.s)
        }
        .monacoCanvas()
        .navigationTitle(SettingsRow.notifications.title)
        .navigationBarTitleDisplayMode(.large)
        .task(id: preferences == nil) { await refresh() }
        .onChange(of: scenePhase) { _, phase in
            if phase == .active { Task { await refresh() } }
        }
    }

    @ViewBuilder private var choices: some View {
        if let preferences, preferences.didFail {
            MonacoErrorRow(thing: "your choices", identifier: "settings-categories-failed") {
                Task { await preferences.load() }
            }
        } else if let preferences, let choices = preferences.choices {
            VStack(spacing: 0) {
                ForEach(NotificationCategory.allCases, id: \.self) { category in
                    SettingsToggleRow(
                        title: category.title, subtitle: category.detail, identifier: category.identifier,
                        isLast: category == NotificationCategory.allCases.last, isEnabled: preferences.canChange,
                        isOn: Binding(
                            get: { choices[category] },
                            set: { enabled in Task { await save(category, enabled, in: preferences) } }))
                }
            }
        } else {
            MonacoRowSkeleton(rows: NotificationCategory.allCases.count, markShape: .none)
                .accessibilityIdentifier("settings-categories-loading")
        }
    }

    private func refresh() async {
        status = await authorization.status()
        await preferences?.load()
    }

    private func turnOn() async {
        guard await authorization.status() == .notDetermined else {
            openPhoneSettings()
            return
        }
        if await authorization.request() { register() }
        status = await authorization.status()
    }

    private func openPhoneSettings() {
        guard let url = URL(string: UIApplication.openNotificationSettingsURLString) else { return }
        openURL(url)
    }

    private func save(
        _ category: NotificationCategory, _ enabled: Bool, in preferences: NotificationPreferencesModel
    ) async {
        if let error = await preferences.set(category, to: enabled) { showError(error) }
    }
}

extension NotificationCategory {
    fileprivate var title: String {
        switch self {
        case .decisionRequests: "Votes and trades"
        case .repliesAndMentions: "Replies and mentions"
        }
    }

    fileprivate var detail: String {
        switch self {
        case .decisionRequests: "Someone wants to trade, or a trade is done"
        case .repliesAndMentions: "Someone is talking to you"
        }
    }

    fileprivate var identifier: String {
        switch self {
        case .decisionRequests: "settings-category-decisions"
        case .repliesAndMentions: "settings-category-replies"
        }
    }
}
