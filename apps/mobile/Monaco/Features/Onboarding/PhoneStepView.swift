import MonacoAPI
import MonacoAnalytics
import MonacoCore
import SwiftUI

enum LinkStepMode {
    case onboarding
    case sheet
}

enum PhoneStepPrimary: Equatable {
    case signInWithNumber
    case link
    case sendCode

    static func resolve(linkedElsewhere: Bool, isCodeStep: Bool) -> PhoneStepPrimary {
        if linkedElsewhere { return .signInWithNumber }
        return isCodeStep ? .link : .sendCode
    }
}

struct PhoneStepView: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(AppSessionStore.self) private var session

    var mode = LinkStepMode.onboarding
    var onContinue: () -> Void = {}
    var linking: (any AccountLinking)?
    var onboarding: OnboardingAPI?

    var body: some View {
        PhoneStepForm(
            mode: mode,
            confirmsSignInPhone: session.profile?.loginProvider == .sms && session.profile?.phoneLinked == false,
            model: PhoneLinkModel(
                linking: linking ?? environment.linking,
                onboarding: onboarding ?? OnboardingAPI(api: environment.api),
                clock: ContinuousClock()),
            onContinue: onContinue,
            onSignOut: { await environment.signOut() },
            onSignInWithNumber: { await environment.signOut(toSignInWithPhone: $0) }
        )
        .analyticsScreen("onboarding_phone", step: mode == .onboarding ? .onboarding(.phoneShown) : nil)
    }
}

private struct PhoneStepForm: View {
    @Environment(AppSessionStore.self) private var session
    @Environment(ToastCenter.self) private var toasts
    @Environment(\.analytics) private var analytics
    @Environment(\.dismiss) private var dismiss

    let mode: LinkStepMode
    let confirmsSignInPhone: Bool
    let onContinue: () -> Void
    let onSignOut: () async -> Void
    let onSignInWithNumber: (String?) async -> Void

    @State private var model: PhoneLinkModel
    @State private var number = ""
    @State private var country = DialCountry.unitedStates
    @FocusState private var focused: Field?

    private enum Field {
        case number
        case code
    }

    init(
        mode: LinkStepMode, confirmsSignInPhone: Bool, model: @autoclosure () -> PhoneLinkModel,
        onContinue: @escaping () -> Void,
        onSignOut: @escaping () async -> Void,
        onSignInWithNumber: @escaping (String?) async -> Void
    ) {
        self.mode = mode
        self.confirmsSignInPhone = confirmsSignInPhone
        self.onContinue = onContinue
        self.onSignOut = onSignOut
        self.onSignInWithNumber = onSignInWithNumber
        _model = State(wrappedValue: model())
    }

    private var e164: String? { country.number(number)?.value }

    private var signInNumber: String? {
        if case .code(let sentTo) = model.step { return sentTo }
        return e164
    }

    private var isCodeStep: Bool {
        if case .code = model.step { return true }
        return false
    }

    private var isConfirming: Bool { confirmsSignInPhone && !model.signInPhoneUnavailable }

    var body: some View {
        if isConfirming {
            confirmingBody
        } else {
            formBody
        }
    }

    private var formBody: some View {
        MonacoAskPage(title: title, isOnCanvas: mode == .onboarding) {
            subtext
            if isCodeStep {
                OTPCodeField(
                    code: $model.code,
                    isFocused: focused == .code,
                    isInvalid: model.caption == .error(LinkCopy.invalidCode),
                    identifier: "phone-step-code-field",
                    focus: { focused = .code }
                ) { _ in
                    Task { await link() }
                }
                .focused($focused, equals: .code)
                .pausesSessionReplay()
            } else {
                PhoneNumberField(
                    number: $number, country: $country, isFocused: focused == .number,
                    isInvalid: model.linkedElsewhere, identifier: "phone-step-number-field",
                    focus: { focused = .number }
                )
                .focused($focused, equals: .number)
                .disabled(model.isBusy)
                .monacoPrivate()
            }
            LinkCaptionLine(caption: model.caption, identifier: "phone-step-caption")
            if isCodeStep { codeActions }
        } dock: {
            primaryButton
        }
        .toolbar {
            FirstRunToolbar(
                signOut: mode == .onboarding
                    ? FirstRunAction(
                        title: OnboardingCopy.signOut, identifier: "onboarding-phone-step-sign-out",
                        isDisabled: model.isBusy
                    ) { Task { await onSignOut() } } : nil,
                skip: FirstRunAction(title: skipTitle, identifier: "phone-step-skip", isDisabled: model.isBusy) {
                    Task { await skip() }
                })
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("onboarding-phone-step")
        .onAppear { focused = .number }
        .onChange(of: number) { model.numberEdited() }
        .onChange(of: isCodeStep) { _, codeStep in
            focused = codeStep ? .code : .number
        }
    }

    @ViewBuilder
    private var subtext: some View {
        if case .code(let sentTo) = model.step {
            MonacoAskNote(LinkCopy.codeSent(to: PhoneReadBack.format(sentTo)))
                .accessibilityIdentifier("phone-step-sent-to")
                .monacoPrivate()
        } else {
            MonacoAskNote(LinkCopy.phoneSubtext)
        }
    }

    private var title: String? {
        guard mode == .onboarding else { return nil }
        return isCodeStep ? LinkCopy.codeTitle : LinkCopy.phoneTitle
    }

    private var primaryAction: PhoneStepPrimary {
        PhoneStepPrimary.resolve(linkedElsewhere: model.linkedElsewhere, isCodeStep: isCodeStep)
    }

    @ViewBuilder
    private var primaryButton: some View {
        switch primaryAction {
        case .signInWithNumber:
            Button {
                Task { await onSignInWithNumber(signInNumber) }
            } label: {
                Text(LinkCopy.signInWithNumber)
            }
            .buttonStyle(.monacoPrimary)
            .disabled(model.isBusy)
            .accessibilityIdentifier("phone-step-sign-in-with-number")
        case .link:
            Button {
                Task { await link() }
            } label: {
                SubmitLabel(
                    isWorking: model.activity == .linking, idle: OnboardingCopy.continueLabel,
                    working: LinkCopy.linking)
            }
            .buttonStyle(.monacoPrimary)
            .disabled(!model.canLink)
            .accessibilityIdentifier("phone-step-continue")
        case .sendCode:
            Button {
                Task { await sendCode() }
            } label: {
                SubmitLabel(
                    isWorking: model.activity == .sending, idle: LinkCopy.sendCode, working: LinkCopy.sendingCode)
            }
            .buttonStyle(.monacoPrimary)
            .disabled(e164 == nil || model.isBusy)
            .accessibilityIdentifier("phone-step-send-code")
        }
    }

    @ViewBuilder private var codeActions: some View {
        ResendCodeButton(cooldown: model.cooldown, identifier: "phone-step-resend") { await model.resend() }
            .disabled(model.isBusy)
        Button(LinkCopy.changeNumber) { model.changeNumber() }
            .buttonStyle(.monacoText)
            .disabled(model.isBusy)
            .padding(.horizontal, MonacoTheme.Space.titleGap)
            .accessibilityIdentifier("phone-step-change-number")
    }

    private var skipTitle: String { mode == .sheet ? LinkCopy.notNow : LinkCopy.skip }

    private func sendCode() async {
        guard let e164 else { return }
        await model.sendCode(to: e164)
    }

    private func link() async {
        handle(await model.link(), linked: true)
    }

    private func skip() async {
        guard mode == .onboarding else {
            dismiss()
            return
        }
        analytics.step(.onboarding(.phoneSkipped))
        handle(await model.skip())
    }

    private func handle(_ result: LinkStepResult, linked: Bool = false) {
        if linked, case .finished = result { analytics.step(.onboarding(.phoneVerified)) }
        switch result {
        case .stay:
            break
        case .toast(let message):
            toasts.current = MonacoToast(message: message)
        case .finished(let profile):
            switch mode {
            case .onboarding:
                onContinue()
                session.profile = profile
            case .sheet:
                session.profile = profile
                toasts.show(success: LinkCopy.phoneAdded)
                dismiss()
            }
        }
    }
}

extension PhoneStepForm {
    fileprivate var confirmingBody: some View {
        MonacoAskPage(title: LinkCopy.confirmingTitle, isOnCanvas: mode == .onboarding) {
            subtext
            SkeletonBlock(height: MonacoFieldChrome.largeHeight, radius: MonacoFieldChrome.largeHeight / 2)
                .skeleton(model.caption == nil)
            LinkCaptionLine(caption: model.caption, identifier: "phone-step-confirm-caption")
        } dock: {
            if model.caption != nil { retryButton }
        }
        .toolbar { confirmingToolbar }
        .accessibilityIdentifier("onboarding-phone-confirming")
        .task { await confirm() }
    }

    @ToolbarContentBuilder
    fileprivate var confirmingToolbar: some ToolbarContent {
        FirstRunToolbar(
            signOut: mode == .onboarding
                ? FirstRunAction(
                    title: OnboardingCopy.signOut, identifier: "onboarding-phone-step-sign-out",
                    isDisabled: model.isBusy
                ) { Task { await onSignOut() } } : nil,
            skip: FirstRunAction(title: skipTitle, identifier: "phone-step-skip", isDisabled: model.isBusy) {
                Task { await skip() }
            })
    }

    fileprivate var retryButton: some View {
        Button {
            Task { await confirm() }
        } label: {
            SubmitLabel(isWorking: model.isBusy, idle: LinkCopy.tryAgain, working: LinkCopy.linking)
        }
        .buttonStyle(.monacoPrimary)
        .disabled(model.isBusy)
        .accessibilityIdentifier("phone-step-confirm-retry")
    }

    fileprivate func confirm() async {
        handle(await model.confirmSignInPhone())
    }
}

struct LinkCaptionLine: View {
    let caption: LinkStepCaption?
    let identifier: String

    var body: some View {
        switch caption {
        case .error(let text):
            Text(text)
                .font(MonacoTheme.Typo.subhead)
                .foregroundStyle(MonacoTheme.loss)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityIdentifier(identifier)
        case .note(let text):
            Text(text)
                .font(MonacoTheme.Typo.subhead)
                .foregroundStyle(MonacoTheme.muted)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityIdentifier(identifier)
        case nil:
            EmptyView()
        }
    }
}
