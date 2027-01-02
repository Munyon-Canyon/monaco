import MonacoCore
import SwiftUI

struct NewAccountStepView: View {
    @Environment(AppEnvironment.self) private var environment

    let onConfirm: () -> Void

    var body: some View {
        MonacoAskPage(title: OnboardingCopy.newAccountTitle) {
            MonacoAskNote(OnboardingCopy.newAccountBody)
                .accessibilityIdentifier("new-account-step-body")
        } dock: {
            Button(OnboardingCopy.createNewAccount, action: onConfirm)
                .buttonStyle(.monacoPrimary)
                .accessibilityIdentifier("new-account-step-create")
            MonacoQuietAction(title: OnboardingCopy.signInAnotherWay) {
                Task { await environment.signOut() }
            }
            .accessibilityIdentifier("new-account-step-sign-in")
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("onboarding-new-account-step")
    }
}
