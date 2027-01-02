#if DEBUG
import Combine
import MonacoCore
import PrivySDK
import SwiftUI

/// Debug-only: the way in (sign-in, the restore, the session gate) against canned state, so QA
/// can screenshot every step of it without Privy or a backend. Launch with
/// `-MonacoWelcomeSample <scenario>`; the bare flag means `code`.
///
/// The sign-in scenarios drive the real `LoginView` through `SampleSignIn`, the service with the network taken out:
/// sending a code succeeds after a beat and every code is turned down, so the screen stays put to
/// be looked at. The gate scenarios draw the gate's own restoring, loading and failure views.
enum WelcomeSampleScenario: String, CaseIterable {
    case welcome
    /// Back on login after the session ended, with the reason over the form.
    case signedOut
    case signInPhone
    case signInEmail
    case addressInvalid
    case sending
    case sendOffline
    /// A code went to a phone number; the code field is empty.
    case code
    /// A code went to an email address.
    case emailCode
    /// The six digits typed in were turned down.
    case codeRejected
    case verifying
    case verifyOffline
    /// Launch, restoring a saved sign-in: the launch mark, held.
    case restoring
    /// The saved sign-in couldn't be checked (offline).
    case restoreFailed
    /// Signed in, and the backend session is opening: Home's shape.
    case gateLoading
    /// The backend session wouldn't open.
    case gateFailed
    /// `EmptyState` where the app puts it: between a section's rules, and under a bare header.
    case emptyStates
    case invitePaste
    case newAccount
    case addPhone
    case connectX
    case notifications

    static let launchArgument = "-MonacoWelcomeSample"

}

struct WelcomeSampleHarness: View {
    let scenario: WelcomeSampleScenario

    var body: some View {
        switch scenario {
        case .welcome, .signedOut, .signInPhone, .signInEmail, .addressInvalid, .sending, .sendOffline,
            .code, .emailCode, .codeRejected, .verifying, .verifyOffline:
            SampleLoginScreen(scenario: scenario)
        case .restoring:
            SessionRestoringView()
        case .restoreFailed:
            SessionFailureView(
                title: SessionGateCopy.restoreFailedTitle,
                message: LoginFailureCopy.restoreOffline,
                onRetry: {},
                onSignOut: {}
            )
        case .gateLoading:
            SessionGateSkeleton()
        case .gateFailed:
            SessionFailureView(
                title: SessionGateCopy.openFailedTitle,
                message: "Can't reach Monaco. Check your connection and try again.",
                detail: "URLError notConnectedToInternet\nlocalhost:8080",
                onRetry: {},
                onSignOut: {}
            )
        case .emptyStates:
            EmptyStateSamples()
        case .invitePaste:
            NavigationStack { InvitePasteView(onPaste: { _ in }, onSkip: {}) }
        case .newAccount:
            NavigationStack { NewAccountStepView(onConfirm: {}) }
        case .addPhone:
            NavigationStack { PhoneStepView() }.environment(AppSessionStore())
        case .connectX:
            NavigationStack { SocialsStepView() }.environment(AppSessionStore())
        case .notifications:
            NavigationStack { PushStepView(prompt: SamplePush.prompt, onDone: {}) }
        }
    }
}

private enum SamplePush {
    private struct Undecided: NotificationAuthorizing {
        func status() async -> PushAuthorization { .notDetermined }
        func request() async -> Bool { false }
        func requestProvisional() async -> Bool { false }
    }

    static let prompt = PushPrePrompt(
        authorization: Undecided(), defaults: UserDefaults(suiteName: "sample-\(UUID().uuidString)") ?? .standard,
        register: {})
}

private struct SampleLoginScreen: View {
    let scenario: WelcomeSampleScenario
    @StateObject private var signIn: SampleSignIn

    init(scenario: WelcomeSampleScenario) {
        self.scenario = scenario
        _signIn = StateObject(wrappedValue: SampleSignIn(scenario: scenario))
    }

    var body: some View {
        switch scenario {
        case .verifying, .verifyOffline:
            LoginView(auth: signIn, methods: [.sms, .email], initialCode: "465354")
        case .welcome, .signedOut:
            LoginView(auth: signIn, methods: [.sms, .email])
        case .emailCode, .signInEmail:
            LoginView(auth: signIn, methods: [.sms, .email], initialMethod: .email, startsAsking: true)
        case .addressInvalid:
            LoginView(auth: signIn, methods: [.sms, .email], startsAsking: true, initialAddress: "202 555")
        case .sending, .sendOffline:
            LoginView(auth: signIn, startsAsking: true, initialAddress: "(202) 555-0100")
        case .code:
            LoginView(auth: signIn, methods: [.sms], initialCode: "465")
        default:
            LoginView(auth: signIn, methods: [.sms], startsAsking: true, initialAddress: "5551234567")
        }
    }
}

/// A canned sign-in: the real service with the network taken out. Sending a code always goes
/// through after a beat; checking one always fails as a wrong code, so a sample never leaves
/// the login screen.
final class SampleSignIn: PrivyAuthService {
    init(scenario: WelcomeSampleScenario) {
        super.init(
            settings: Config.privy,
            privy: PrivyAuthService.processInstance?.privy
                ?? PrivySdk.initialize(config: PrivyAuthService.privyConfig(Config.privy))
        )
        switch scenario {
        case .signedOut:
            flow = LoginFlow()
            lastSignOutReason = LoginFailureCopy.sessionExpired
        case .welcome, .signInPhone, .signInEmail, .addressInvalid:
            flow = LoginFlow()
        case .sending:
            var sending = LoginFlow()
            _ = sending.beginSend()
            flow = sending
        case .sendOffline:
            var offline = LoginFlow()
            offline.sendFailed(message: OTPCode.offlineMessage)
            flow = offline
        case .code:
            flow = SampleSignIn.onCodeStep(sentTo: "+15551234567")
        case .emailCode:
            flow = SampleSignIn.onCodeStep(sentTo: "logan.norman@example.com")
        case .codeRejected:
            var rejected = SampleSignIn.onCodeStep(sentTo: "+15551234567")
            _ = rejected.beginVerify()
            rejected.verifyFailed(message: OTPCode.rejectedMessage)
            flow = rejected
        case .verifying:
            var verifying = SampleSignIn.onCodeStep(sentTo: "+15551234567")
            _ = verifying.beginVerify()
            flow = verifying
        case .verifyOffline:
            var offline = SampleSignIn.onCodeStep(sentTo: "+15551234567")
            _ = offline.beginVerify()
            offline.verifyFailed(message: OTPCode.offlineMessage)
            flow = offline
        case .restoring, .restoreFailed, .gateLoading, .gateFailed, .emptyStates, .invitePaste, .newAccount,
            .addPhone, .connectX, .notifications:
            flow = LoginFlow()
        }
    }

    override func sendSMSCode(to phoneNumberE164: String) async {
        await pretendToSend(to: phoneNumberE164)
    }

    override func loginWithSMSCode(_ code: String, sentTo phoneNumberE164: String) async {
        await turnDownCode()
    }

    override func sendEmailCode(to email: String) async {
        await pretendToSend(to: email)
    }

    override func loginWithEmailCode(_ code: String, sentTo email: String) async {
        await turnDownCode()
    }

    private func pretendToSend(to destination: String) async {
        guard flow.beginSend() else { return }
        lastSignOutReason = nil
        await SampleDelay.sleep(for: .milliseconds(600))
        flow.sendSucceeded(destination: destination)
    }

    private func turnDownCode() async {
        guard flow.beginVerify() else { return }
        await SampleDelay.sleep(for: .milliseconds(600))
        flow.verifyFailed(message: OTPCode.rejectedMessage)
    }

    private static func onCodeStep(sentTo destination: String) -> LoginFlow {
        var flow = LoginFlow()
        _ = flow.beginSend()
        flow.sendSucceeded(destination: destination)
        return flow
    }
}

/// `EmptyState` in the places the app uses it, to check it against the rules around it.
private struct EmptyStateSamples: View {
    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: MonacoTheme.Space.xl) {
                    section("Holdings") {
                        MonacoGroupedList {
                            EmptyState(
                                title: "Nothing bought yet",
                                message: "Fund, then propose the first buy.",
                                actionTitle: "Fund"
                            ) {}
                        }
                    }
                    section("Top cabals") {
                        MonacoGroupedList {
                            EmptyState(
                                title: "No cabal has put money in yet",
                                message: "The first one to fund takes the top spot."
                            )
                        }
                    }
                    section("Your cabals") {
                        EmptyState(
                            title: "No money in a cabal yet",
                            message: "Cabals you fund show up here with their value. "
                                + "Fund one you're in, or find one to join.",
                            actionTitle: "Go to Cabals"
                        ) {}
                    }
                }
                .padding(.vertical, MonacoTheme.Space.m)
            }
            .monacoCanvas()
            .navigationTitle("Empty states")
        }
    }

    private func section<Content: View>(_ title: String, @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
            MonacoSectionHeader(title)
                .padding(.horizontal, MonacoTheme.Space.gutter)
            content()
        }
    }
}

final class WelcomeSampleHarnessEntry: SampleHarnessEntry {
    @MainActor
    override class func root(arguments: [String], auth _: PrivyAuthService) -> AnyView? {
        return scenarioRoot(
            WelcomeSampleScenario.self, flag: WelcomeSampleScenario.launchArgument, arguments: arguments
        ) { scenario in
            return AnyView(WelcomeSampleHarness(scenario: scenario))
        }
    }
}
#endif
