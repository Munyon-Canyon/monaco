import MonacoAPI
import MonacoAnalytics
import MonacoCore
import SwiftUI

struct SocialsStepView: View {
    @Environment(AppEnvironment.self) private var environment

    var mode = LinkStepMode.onboarding
    var onContinue: () -> Void = {}

    var body: some View {
        SocialsStepForm(
            mode: mode,
            model: XLinkModel(
                linking: environment.linking, onboarding: OnboardingAPI(api: environment.api), clock: ContinuousClock()),
            onContinue: onContinue,
            onSignOut: { await environment.signOut() }
        )
        .analyticsScreen("onboarding_socials", step: mode == .onboarding ? .onboarding(.xShown) : nil)
    }
}

private struct SocialsStepForm: View {
    @Environment(AppSessionStore.self) private var session
    @Environment(ToastCenter.self) private var toasts
    @Environment(\.analytics) private var analytics
    @Environment(\.dismiss) private var dismiss

    let mode: LinkStepMode
    let onContinue: () -> Void
    let onSignOut: () async -> Void

    @State private var model: XLinkModel

    init(
        mode: LinkStepMode, model: @autoclosure () -> XLinkModel, onContinue: @escaping () -> Void,
        onSignOut: @escaping () async -> Void
    ) {
        self.mode = mode
        self.onContinue = onContinue
        self.onSignOut = onSignOut
        _model = State(wrappedValue: model())
    }

    var body: some View {
        MonacoAskPage(title: mode == .onboarding ? LinkCopy.xTitle : nil, isOnCanvas: mode == .onboarding) {
            MonacoAskNote(LinkCopy.xSubtext)
            LinkCaptionLine(caption: model.caption, identifier: "socials-step-caption")
        } dock: {
            primaryButton
        }
        .toolbar {
            FirstRunToolbar(
                signOut: mode == .onboarding
                    ? FirstRunAction(
                        title: OnboardingCopy.signOut, identifier: "onboarding-socials-step-sign-out",
                        isDisabled: model.isBusy
                    ) { Task { await onSignOut() } } : nil,
                skip: model.connectHidden
                    ? nil
                    : FirstRunAction(title: skipTitle, identifier: "socials-step-skip", isDisabled: model.isBusy) {
                        Task { await skip() }
                    })
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("onboarding-socials-step")
    }

    @ViewBuilder
    private var primaryButton: some View {
        if model.connectHidden {
            Button {
                Task { await skip() }
            } label: {
                Text(skipTitle)
            }
            .buttonStyle(.monacoPrimary)
            .disabled(model.isBusy)
            .accessibilityIdentifier("socials-step-skip")
        } else {
            Button {
                Task {
                    let result = await model.connect()
                    if model.linkUnavailable {
                        await leaveUnavailableStep()
                    } else {
                        handle(result, linked: true)
                    }
                }
            } label: {
                SubmitLabel(
                    isWorking: model.activity == .connecting, idle: LinkCopy.connectX, working: LinkCopy.connecting)
            }
            .buttonStyle(.monacoPrimary)
            .disabled(model.isBusy)
            .accessibilityIdentifier("socials-step-connect")
        }
    }

    private var skipTitle: String { mode == .sheet ? LinkCopy.notNow : LinkCopy.skip }

    private func skip() async {
        guard mode == .onboarding else {
            dismiss()
            return
        }
        analytics.step(.onboarding(.xSkipped))
        handle(await model.skip())
    }

    private func leaveUnavailableStep() async {
        session.nudgeDismissed = true
        await skip()
    }

    private func handle(_ result: LinkStepResult, linked: Bool = false) {
        if linked, case .finished = result { analytics.step(.onboarding(.xLinked)) }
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
                toasts.show(success: LinkCopy.xConnected)
                dismiss()
            }
        }
    }
}
