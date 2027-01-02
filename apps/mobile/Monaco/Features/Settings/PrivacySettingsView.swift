import MonacoAPI
import MonacoCore
import SwiftUI

nonisolated struct PrivacySettingsRoute: AppRoute {
    @MainActor func destination() -> some View {
        PrivacySettingsView()
    }
}

struct PrivacySettingsView: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts

    var body: some View {
        PrivacySettingsList(
            viewerID: environment.viewer?.userID,
            signOutEverywhere: { await environment.signOutEverywhere() },
            showError: { toasts.show($0) },
            open: { route in environment.navigator.open(route, in: environment.navigator.selectedTab) })
    }
}

struct PrivacySettingsList: View {
    let viewerID: String?
    @State var isConfirming = false
    let signOutEverywhere: () async -> Bool
    let showError: (APIError) -> Void
    let open: (any AppRoute) -> Void

    var body: some View {
        ScrollView {
            if isConfirming {
                SettingsConfirmPanel(
                    title: SettingsCopy.signOutEverywhereTitle, message: SettingsCopy.signOutEverywhereMessage,
                    confirm: SettingsCopy.signOutEverywhere, identifier: "profile-sign-out-everywhere",
                    stay: { isConfirming = false }, action: endEverySession)
            } else {
                sections
            }
        }
        .monacoCanvas()
        .navigationTitle(SettingsRow.privacy.title)
        .navigationBarTitleDisplayMode(.inline)
    }

    private var sections: some View {
        VStack(spacing: MonacoTheme.Space.section) {
            AnalyticsToggleRow()
            ForEach(SettingsRow.privacyGroups, id: \.self) { group in
                MonacoMenuGroup {
                    ForEach(group.filter { $0 != .viewAsOthers || viewerID != nil }) { row in
                        link(for: row)
                            .buttonStyle(.monacoRow)
                            .accessibilityIdentifier(row.identifier)
                    }
                }
                .padding(.horizontal, MonacoTheme.Space.gutter)
            }
        }
        .padding(.vertical, MonacoTheme.Space.s)
    }

    @ViewBuilder private func link(for row: SettingsRow) -> some View {
        let label = MonacoMenuRow(
            title: row.title, systemImage: row.systemImage, isDestructive: row == .deleteAccount)
        if row == .advanced {
            NavigationLink {
                AdvancedSettingsView()
            } label: {
                label
            }
        } else {
            Button {
                tap(row)
            } label: {
                label
            }
        }
    }

    private func tap(_ row: SettingsRow) {
        switch row {
        case .viewAsOthers: if let viewerID { open(UserProfileRoute(userID: viewerID)) }
        case .blockedPeople: open(BlockedPeopleRoute())
        case .signOutEverywhere: isConfirming = true
        case .deleteAccount: open(DeleteAccountRoute())
        default: break
        }
    }

    private func endEverySession() async {
        guard await !signOutEverywhere() else { return }
        showError(.transport(URLError(.notConnectedToInternet)))
        isConfirming = false
    }
}
