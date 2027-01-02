import MonacoCore
import SwiftUI
import UIKit

/// Which of the service's two one-time-code paths a destination goes through.
enum OTPChannel {
    case sms
    case email
}

struct OTPDestination {
    let channel: OTPChannel
    let title: String
    /// Shown under the field once what's typed can't be sent to.
    let invalidHint: String
    let switchLabel: String
    let addressFieldIdentifier: String
    let identifierPrefix: String
    /// The address in the shape the provider needs, or nil when it isn't one yet.
    let normalize: (String, DialCountry) -> String?
}

/// The code's rules and look, shared by both methods.
enum OTPCode {
    static let length = 6

    /// The provider turned the code down. The one failure that is about what is in the field.
    static var rejectedMessage: String {
        LoginFailureCopy.message(for: .codeRejected, step: .verifyCode)
    }

    static var offlineMessage: String {
        LoginFailureCopy.message(for: .offline, step: .sendCode)
    }
}

extension LoginFlow {
    var isOnCodeStep: Bool {
        if case .authenticated = phase { return true }
        return isCodeEntry
    }
}

/// What the form says besides its helper: an error or an in-flight note as a notice, an address
/// hint as the line above the helper. One slot, so two notices never stack up.
enum OTPFieldCaption: Equatable {
    /// The last request failed. Set in `loss`.
    case error(String)
    /// What's typed can't be sent to yet.
    case hint(String)
    /// What is happening, or just happened.
    case note(String)

    static let sendingCode = "Sending your sign-in code\u{2026}"
    static let verifyingCode = "Verifying your code\u{2026}"
    static let sendingNewCode = "Sending a new code\u{2026}"
    static let newCodeSent = "New code sent."

    var text: String {
        switch self {
        case .error(let text), .hint(let text), .note(let text): return text
        }
    }

    static func resolve(
        phase: LoginPhase,
        isCodeStep: Bool,
        invalidHint: String?,
        resent: Bool
    ) -> OTPFieldCaption? {
        if case .failed(let message) = phase { return .error(message) }
        if isCodeStep {
            switch phase {
            case .verifyingCode: return .note(verifyingCode)
            case .sendingCode: return .note(sendingNewCode)
            default: return resent ? .note(newCodeSent) : nil
            }
        }
        if phase == .sendingCode { return .note(sendingCode) }
        return invalidHint.map { .hint($0) }
    }
}

struct OTPLoginForm<Footer: View>: View {
    @ObservedObject var auth: PrivyAuthService
    let destination: OTPDestination
    private let footer: Footer

    private static var emailPrompt: String { "Email address" }

    @State private var address: String
    @State private var country = DialCountry.unitedStates
    @State private var otpCode: String
    /// A new code went out after the first one. Said once under the boxes, until the member types.
    @State private var resent = false
    @State private var cooldown = ResendCooldown(clock: ContinuousClock())
    @State private var addressHintArmed: Bool
    @FocusState private var focusedField: Field?
    @Environment(\.analytics) private var analytics

    private enum Field {
        case address
        case code
    }

    init(
        auth: PrivyAuthService,
        destination: OTPDestination,
        initialCode: String = "",
        initialAddress: String = "",
        @ViewBuilder footer: () -> Footer
    ) {
        self.auth = auth
        self.destination = destination
        self.footer = footer()
        _otpCode = State(initialValue: initialCode)
        _address = State(initialValue: initialAddress)
        _addressHintArmed = State(
            initialValue: !initialAddress.isEmpty && destination.normalize(initialAddress, .unitedStates) == nil)
    }

    // The form calls the service itself rather than through closures a parent view
    // handed it: the stored `(String) async -> Void` went through reabstraction thunks that
    // crashed with a bus error in `swift_retain` on the first send.
    private func send(_ address: String) async {
        analytics.loginStarted()
        switch destination.channel {
        case .sms: await auth.sendSMSCode(to: address)
        case .email: await auth.sendEmailCode(to: address)
        }
    }

    private func verify(_ code: String, sentTo address: String) async {
        switch destination.channel {
        case .sms: await auth.loginWithSMSCode(code, sentTo: address)
        case .email: await auth.loginWithEmailCode(code, sentTo: address)
        }
    }

    var body: some View {
        MonacoAskPage(title: isCodeStep ? LinkCopy.codeTitle : destination.title) {
            if isCodeStep {
                codeField
                codeStatus
            } else {
                addressField
                problemLine
                footer
            }
        } dock: {
            dockButton
        }
        .monacoPrivate()
        .pausesSessionReplay(isCodeStep)
        .onAppear {
            if isCodeStep { restartCooldown() }
            focusedField = isCodeStep ? .code : .address
        }
        .onChange(of: auth.flow.phase) { _, phase in
            guard case .failed(let message) = phase else { return }
            if message == OTPCode.rejectedMessage {
                otpCode = ""
            }
            Haptics.warning()
            AccessibilityNotification.Announcement(message).post()
        }
        .onChange(of: caption) { _, latest in
            switch latest {
            case .note(let text), .hint(let text): AccessibilityNotification.Announcement(text).post()
            case .error, nil: break
            }
        }
        .onChange(of: isCodeStep) { _, onCodeStep in
            otpCode = ""
            resent = false
            if onCodeStep { restartCooldown() }
            focusedField = onCodeStep ? .code : .address
        }
        .onChange(of: address) {
            addressHintArmed = false
            auth.clearLoginFailure()
        }
        .onChange(of: country) { addressHintArmed = false }
    }
}

extension OTPLoginForm {
    // MARK: Pieces

    @ViewBuilder private var addressField: some View {
        switch destination.channel {
        case .sms:
            PhoneNumberField(
                number: $address, country: $country, isFocused: focusedField == .address,
                isInvalid: showsAddressHint, identifier: destination.addressFieldIdentifier,
                focus: { focusedField = .address }
            )
            .focused($focusedField, equals: .address)
            .disabled(auth.flow.isBusy)
        case .email:
            HStack(spacing: MonacoTheme.Space.s) {
                TextField(
                    Self.emailPrompt, text: $address,
                    prompt: Text(Self.emailPrompt).foregroundStyle(MonacoTheme.secondaryText)
                )
                .keyboardType(.emailAddress)
                .textContentType(.emailAddress)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .submitLabel(.continue)
                .onSubmit { Task { await sendCode() } }
                .accessibilityIdentifier(destination.addressFieldIdentifier)
                if !address.isEmpty {
                    MonacoClearButton { address = "" }
                }
            }
            .monacoLargeField(
                isFocused: focusedField == .address, isInvalid: showsAddressHint,
                focus: { focusedField = .address }
            )
            .focused($focusedField, equals: .address)
            .disabled(auth.flow.isBusy)
        }
    }

    private var codeField: some View {
        OTPCodeField(
            code: $otpCode,
            isFocused: focusedField == .code,
            isInvalid: codeWasRejected,
            identifier: "\(destination.identifierPrefix)CodeField",
            focus: { focusedField = .code }
        ) { code in
            guard !auth.flow.isBusy else { return }
            Task { await submitCode(code) }
        }
        .focused($focusedField, equals: .code)
        .onChange(of: otpCode) { _, newValue in
            if !newValue.isEmpty {
                resent = false
                if auth.pendingUser == nil {
                    auth.clearLoginFailure()
                }
            }
        }
    }

    @ViewBuilder private var codeStatus: some View {
        problemLine
        if case .note(let text) = caption, auth.flow.isBusy {
            HStack(spacing: MonacoTheme.Space.s) {
                ProgressView().controlSize(.mini).tint(MonacoTheme.secondaryText)
                captionText(text, color: MonacoTheme.secondaryText)
            }
            .frame(minHeight: MonacoButtonMetrics.hitTarget)
        } else {
            if case .note(let text) = caption { captionText(text, color: MonacoTheme.secondaryText) }
            ResendCodeButton(
                cooldown: cooldown, identifier: "\(destination.identifierPrefix)ResendCodeButton"
            ) { await resendCode() }
        }
    }

    @ViewBuilder private var problemLine: some View {
        switch caption {
        case .error(let text), .hint(let text):
            captionText(text, color: MonacoTheme.loss)
                .accessibilityIdentifier("\(destination.identifierPrefix)Problem")
        case .note, nil:
            EmptyView()
        }
    }

    private func captionText(_ text: String, color: Color) -> some View {
        Text(text)
            .font(MonacoTheme.Typo.subhead)
            .foregroundStyle(color)
            .fixedSize(horizontal: false, vertical: true)
            .padding(.horizontal, MonacoTheme.Space.titleGap)
    }

    @ViewBuilder private var dockButton: some View {
        if !isCodeStep {
            Button {
                Task { await sendCode() }
            } label: {
                SubmitLabel(
                    isWorking: auth.flow.phase == .sendingCode, idle: OTPPrimaryAction.send,
                    working: OTPPrimaryAction.sending)
            }
            .buttonStyle(.monacoPrimary)
            .disabled(address.isEmpty || auth.flow.isBusy)
            .accessibilityIdentifier("\(destination.identifierPrefix)SendCodeButton")
        } else if canRetryCode {
            Button(OTPPrimaryAction.retry) {
                Task { await submitCode(otpCode) }
            }
            .buttonStyle(.monacoPrimary)
            .accessibilityIdentifier("\(destination.identifierPrefix)VerifyButton")
        }
    }
}

enum OTPPrimaryAction {
    static let send = "Continue"
    static let sending = "Sending\u{2026}"
    static let retry = "Try again"
}

struct ResendCodeButton: View {
    let cooldown: ResendCooldown
    let identifier: String
    let resend: () async -> Void

    var body: some View {
        TimelineView(.periodic(from: .now, by: 1)) { _ in
            Button {
                Task { await resend() }
            } label: {
                Text(cooldown.label)
                    .foregroundStyle(cooldown.canResend ? MonacoTheme.ink : MonacoTheme.secondaryText)
                    .monospacedDigit()
            }
            .buttonStyle(.monacoText)
            .disabled(!cooldown.canResend)
            .padding(.horizontal, MonacoTheme.Space.titleGap)
            .accessibilityIdentifier(identifier)
        }
    }
}

extension OTPLoginForm {
    // MARK: Actions

    private func sendCode() async {
        guard let normalized = destination.normalize(address, country) else {
            addressHintArmed = true
            return
        }
        await send(normalized)
    }

    /// Keeps whatever the member has typed unless the new code actually went out: a throttled
    /// resend used to wipe the field it was about to be typed into.
    private func resendCode() async {
        guard let sentTo = auth.flow.destination, !auth.flow.isBusy else { return }
        await send(sentTo)
        if case .awaitingCode = auth.flow.phase {
            otpCode = ""
            resent = true
            restartCooldown()
            focusedField = .code
        }
    }

    private func submitCode(_ code: String) async {
        if auth.pendingUser != nil {
            guard !auth.flow.isBusy else { return }
            await auth.retryPendingSignIn()
            return
        }
        guard code.count == OTPCode.length, !auth.flow.isBusy, let sentTo = auth.flow.destination else { return }
        await verify(code, sentTo: sentTo)
    }

    private func restartCooldown() {
        cooldown = ResendCooldown(clock: ContinuousClock())
        cooldown.restart()
    }

    // MARK: Derived state

    private var isCodeStep: Bool { auth.flow.isOnCodeStep }

    private var showsAddressHint: Bool {
        !isCodeStep && addressHintArmed && destination.normalize(address, country) == nil
    }

    private var canRetryCode: Bool {
        guard !auth.flow.isBusy else { return false }
        if auth.pendingUser != nil { return true }
        guard case .failed = auth.flow.phase else { return false }
        return otpCode.count == OTPCode.length
    }

    /// Only a turned-down code marks the field; "no connection" is not about what is in it.
    private var codeWasRejected: Bool {
        auth.flow.phase == .failed(message: OTPCode.rejectedMessage)
    }

    private var caption: OTPFieldCaption? {
        OTPFieldCaption.resolve(
            phase: auth.flow.phase,
            isCodeStep: isCodeStep,
            invalidHint: showsAddressHint ? destination.invalidHint : nil,
            resent: resent
        )
    }
}
