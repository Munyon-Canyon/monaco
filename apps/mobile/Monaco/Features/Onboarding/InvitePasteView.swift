import MonacoCore
import SwiftUI
import UIKit

enum LaunchRecord {
    static let isFirstLaunch = FirstLaunchMarker(store: UserDefaults.standard).registerLaunch()
}

struct InviteGatedLoginView: View {
    @ObservedObject var auth: PrivyAuthService
    @Environment(ToastCenter.self) private var toasts
    @State private var model = InvitePasteModel(
        store: UserDefaults.standard, now: { Date() }, track: { ReferralAnalytics.capture($0) })
    @State private var step = Step.deciding

    private enum Step {
        case deciding
        case paste
        case login
    }

    var body: some View {
        switch step {
        case .deciding:
            Color.clear.task { await decide() }
        case .paste:
            NavigationStack {
                InvitePasteView(
                    onPaste: { url in
                        let result = model.paste(url)
                        toasts.current = MonacoToast(message: result.toast, isSuccess: result == .added)
                        if result == .added { step = .login }
                    },
                    onSkip: {
                        model.skip()
                        step = .login
                    })
            }
        case .login:
            LoginView(auth: auth)
        }
    }

    private func decide() async {
        let offer = await model.shouldOffer(isFirstLaunch: LaunchRecord.isFirstLaunch) {
            let probableURL: PartialKeyPath<UIPasteboard.DetectedValues> = \.probableWebURL
            let found = try? await UIPasteboard.general.detectedPatterns(for: [probableURL])
            return found?.contains(probableURL) ?? false
        }
        step = offer ? .paste : .login
    }
}

struct InvitePasteView: View {
    let onPaste: (URL) -> Void
    let onSkip: () -> Void

    var body: some View {
        MonacoAskPage(title: "Were you\ninvited?") {
            MonacoAskNote("Paste the link your friend sent you.")
        } dock: {
            PasteButton(payloadType: URL.self) { urls in
                guard let url = urls.first else { return }
                Task { @MainActor in onPaste(url) }
            }
            .tint(MonacoTheme.surfaceSunken)
            .labelStyle(.titleOnly)
            .buttonBorderShape(.capsule)
            .controlSize(.large)
            .background {
                Capsule().strokeBorder(MonacoTheme.secondaryText, lineWidth: 1).padding(-1)
            }
            .accessibilityLabel("Paste invite")
            .accessibilityIdentifier("invite-paste-button")

            MonacoQuietAction(title: "Skip", action: onSkip)
                .accessibilityIdentifier("invite-skip-button")
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("invite-paste-screen")
    }
}
