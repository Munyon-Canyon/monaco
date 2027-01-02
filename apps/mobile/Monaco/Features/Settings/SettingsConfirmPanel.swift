import SwiftUI

struct SettingsConfirmPanel: View {
    let title: String
    let message: String
    let confirm: String
    let identifier: String
    let stay: () -> Void
    let action: () async -> Void

    @State private var isWorking = false
    @AccessibilityFocusState private var isTitleFocused: Bool

    var body: some View {
        MonacoCard {
            VStack(alignment: .leading, spacing: MonacoTheme.Space.sm) {
                Text(title)
                    .font(MonacoTheme.Typo.section)
                    .foregroundStyle(MonacoTheme.primaryText)
                    .accessibilityAddTraits(.isHeader)
                    .accessibilityFocused($isTitleFocused)
                    .accessibilityIdentifier("\(identifier)-title")
                Text(message)
                    .font(MonacoTheme.Typo.subhead)
                    .foregroundStyle(MonacoTheme.muted)
                    .fixedSize(horizontal: false, vertical: true)
                Button {
                    guard !isWorking else { return }
                    isWorking = true
                    Task {
                        await action()
                        isWorking = false
                    }
                } label: {
                    SubmitLabel(isWorking: isWorking, idle: confirm, working: "Signing out…")
                }
                .buttonStyle(.monacoPrimary)
                .accessibilityIdentifier("\(identifier)-confirm")
                .padding(.top, MonacoTheme.Space.sm)
                Button(SettingsCopy.stayLabel, action: stay)
                    .buttonStyle(.monacoOutline)
                    .accessibilityIdentifier("\(identifier)-cancel")
            }
            .disabled(isWorking)
            .padding(MonacoTheme.Space.s)
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .padding(.top, MonacoTheme.Space.m)
        .onAppear { isTitleFocused = true }
    }
}
