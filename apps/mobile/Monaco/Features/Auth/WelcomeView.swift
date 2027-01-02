import SwiftUI

struct WelcomeView: View {
    let signOutReason: String?
    let onContinue: () -> Void

    var body: some View {
        ZStack {
            MonacoCoverWall()
            MonacoWordmark(.welcome, isTitle: true)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .ignoresSafeArea()
            VStack(spacing: MonacoTheme.Space.sm) {
                if let signOutReason {
                    MonacoNotice(.info, message: signOutReason)
                        .accessibilityIdentifier("signOutReasonNotice")
                }
                #if DEBUG
                DevSignInButton()
                #endif
                MonacoButtonPair {
                    Button("Log in", action: onContinue)
                        .buttonStyle(.monacoSecondary)
                        .accessibilityIdentifier("welcome-log-in")
                    Button("Sign up", action: onContinue)
                        .buttonStyle(.monacoPrimary)
                        .accessibilityIdentifier("welcome-sign-up")
                }
            }
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .padding(.bottom, MonacoTheme.Space.s)
            .frame(maxHeight: .infinity, alignment: .bottom)
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("welcome-screen")
    }
}

#Preview {
    WelcomeView(signOutReason: nil, onContinue: {})
}
