import MonacoCore
import SwiftUI

// The login views take `PrivyAuthService` itself. They used to be generic over a protocol so
// the Debug harness could hand them a canned sign-in; the async witness call through that
// generic crashed with a bus error in `swift_retain` on the first "Send code" (a clean build
// did not help). The harness now subclasses the service instead, which is plain class
// dispatch and works.

/// The two ways in. Which of them are on comes from the build (`Config.privy`).
enum LoginMethod: CaseIterable {
    case sms, email

    /// The methods turned on, texting first.
    static func available(sms: Bool, email: Bool) -> [LoginMethod] {
        allCases.filter { $0 == .sms ? sms : email }
    }

    static var configured: [LoginMethod] {
        available(sms: Config.privy.smsLoginEnabled, email: Config.privy.emailLoginEnabled)
    }
}

struct LoginView: View {
    @ObservedObject var auth: PrivyAuthService

    private let methods: [LoginMethod]
    private let initialCode: String
    private let initialAddress: String

    @State private var method: LoginMethod
    @State private var isAsking: Bool
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    init(
        auth: PrivyAuthService,
        methods: [LoginMethod] = LoginMethod.configured,
        initialMethod: LoginMethod? = nil,
        startsAsking: Bool = false,
        initialCode: String = "",
        initialAddress: String = ""
    ) {
        self.auth = auth
        self.methods = methods
        self.initialCode = initialCode
        self.initialAddress = initialAddress.isEmpty ? auth.signInHint?.address ?? "" : initialAddress
        let preferred = initialMethod ?? auth.signInHint?.method ?? .sms
        _method = State(initialValue: methods.contains(preferred) ? preferred : methods.first ?? .sms)
        _isAsking = State(initialValue: startsAsking || auth.signInHint != nil || auth.flow.isOnCodeStep)
    }

    var body: some View {
        NavigationStack {
            Group {
                if isAsking {
                    form.transition(reduceMotion ? .identity : .move(edge: .trailing).combined(with: .opacity))
                } else {
                    WelcomeView(signOutReason: auth.lastSignOutReason) { isAsking = true }
                        .transition(.opacity)
                }
            }
            .toolbar {
                if isAsking {
                    ToolbarItem(placement: .topBarLeading) {
                        MonacoGlassButton(systemImage: "chevron.left", accessibilityLabel: "Back", action: back)
                            .disabled(auth.flow.isBusy)
                            .accessibilityIdentifier("login-back")
                    }
                    .withoutGlass()
                }
            }
            .toolbar(isAsking ? .visible : .hidden, for: .navigationBar)
            .animation(reduceMotion ? nil : .easeOut(duration: MonacoTheme.Motion.change), value: isAsking)
        }
        .analyticsScreen("login")
        .tint(MonacoTheme.accent)
    }

    private var form: some View {
        OTPLoginForm(
            auth: auth, destination: method == .sms ? .sms : .email, initialCode: initialCode,
            initialAddress: initialAddress
        ) {
            if let other = methods.first(where: { $0 != method }) {
                Button((other == .sms ? OTPDestination.sms : .email).switchLabel) {
                    auth.resetLoginFlow()
                    method = other
                }
                .buttonStyle(.monacoText)
                .disabled(auth.flow.isBusy)
                .padding(.leading, MonacoTheme.Space.xs)
                .accessibilityIdentifier("login-switch-method")
            }
        }
        .id(method)
    }

    private func back() {
        if !auth.flow.isOnCodeStep { isAsking = false }
        auth.resetLoginFlow()
    }
}

#Preview {
    LoginView(auth: PrivyAuthService())
}
