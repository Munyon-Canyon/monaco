import MonacoAPI
import MonacoCore
import SwiftUI

struct HandleStepView: View {
    @Environment(AppEnvironment.self) private var environment

    var onContinue: () -> Void = {}
    var sessions: SessionAPI?
    var name: String?
    var draft = ""
    var continuesWhenAvailable = false

    var body: some View {
        HandleStepForm(
            sessions: sessions ?? SessionAPI(api: environment.api), initialName: name, initialDraft: draft,
            continuesWhenAvailable: continuesWhenAvailable, onContinue: onContinue)
    }
}

private struct HandleStepForm: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(AppSessionStore.self) private var session
    @Environment(ToastCenter.self) private var toasts

    let sessions: SessionAPI
    let initialName: String?
    let continuesWhenAvailable: Bool
    let onContinue: () -> Void

    @State private var checker: HandleAvailabilityChecker
    @State private var name = ""
    @State private var nameProblem: String?
    @State private var draft: String
    @State private var status = HandleStatus.idle
    @State private var isSaving = false
    @State private var submissions: [String: IdempotentSubmission] = [:]
    @State private var isEnteringReferral = false
    @FocusState private var focused: Field?

    private enum Field {
        case name, handle
    }

    init(
        sessions: SessionAPI, initialName: String?, initialDraft: String, continuesWhenAvailable: Bool,
        onContinue: @escaping () -> Void
    ) {
        self.sessions = sessions
        self.initialName = initialName
        self.continuesWhenAvailable = continuesWhenAvailable
        self.onContinue = onContinue
        _checker = State(initialValue: HandleAvailabilityChecker(sessions: sessions, clock: ContinuousClock()))
        _draft = State(initialValue: initialDraft)
    }

    private var profile: SessionProfile? { session.profile }

    private var claimable: String? {
        guard !isSaving, let handle = status.claimable, handle == HandleInput.normalize(draft) else { return nil }
        return handle
    }

    private var canContinue: Bool {
        claimable != nil && DisplayNameRules.validationMessage(for: name) == nil
    }

    private var shownNameProblem: String? {
        name.isEmpty ? nil : DisplayNameRules.validationMessage(for: name) ?? nameProblem
    }

    var body: some View {
        MonacoAskPage {
            FirstRunFace()
            nameField
            if let shownNameProblem {
                problem(shownNameProblem).accessibilityIdentifier("name-step-problem")
            }
            handleField
            if showsStatusLine { statusLine }
            if let reason = profile.flatMap({ HandleInput.stepReason(for: $0).subtext }) {
                MonacoAskNote(reason).accessibilityIdentifier("handle-step-subtext")
            }
            if profile.map({ environment.referrals.offersManualEntry(userID: $0.userID) }) == true {
                Button("Have an invite code?") { isEnteringReferral = true }
                    .buttonStyle(.monacoText)
                    .padding(.horizontal, MonacoTheme.Space.titleGap)
                    .accessibilityIdentifier("onboarding-handle-step-referral")
            }
        } dock: {
            continueButton
        }
        .toolbar {
            ToolbarItem(placement: .topBarLeading) {
                MonacoGlassButton(systemImage: "chevron.left", accessibilityLabel: OnboardingCopy.signOut) {
                    Task { await environment.signOut() }
                }
                .disabled(isSaving)
                .accessibilityIdentifier("onboarding-handle-step-sign-out")
            }
            .withoutGlass()
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("onboarding-handle-step")
        .task { for await next in await checker.statuses() { status = next } }
        .task(id: draft) { await checker.update(draft) }
        .onChange(of: status) { _, _ in
            if case .available = status { AccessibilityNotification.Announcement(statusLabel).post() }
            if continuesWhenAvailable, canContinue { Task { await save() } }
        }
        .onChange(of: name) { nameProblem = nil }
        .onAppear {
            if name.isEmpty { name = initialName ?? profile?.displayName ?? "" }
            focused = name.isEmpty ? .name : .handle
        }
        .sheet(isPresented: $isEnteringReferral) {
            if let userID = profile?.userID {
                ReferralCodeSheet(attacher: environment.referrals, userID: userID, onAttached: {})
            }
        }
    }

    private var nameField: some View {
        HStack(spacing: MonacoTheme.Space.s) {
            TextField(
                OnboardingCopy.namePrompt, text: $name,
                prompt: Text(OnboardingCopy.namePrompt).foregroundStyle(MonacoTheme.secondaryText)
            )
            .textContentType(.name)
            .textInputAutocapitalization(.words)
            .autocorrectionDisabled()
            .submitLabel(.next)
            .focused($focused, equals: .name)
            .onSubmit { focused = .handle }
            .accessibilityIdentifier("name-step-field")
            if !name.isEmpty {
                MonacoClearButton { name = "" }
            }
        }
        .monacoLargeField(
            isFocused: focused == .name, isInvalid: shownNameProblem != nil, focus: { focused = .name }
        )
        .monacoPrivate()
        .disabled(isSaving)
    }

    private var handleField: some View {
        HStack(spacing: MonacoTheme.Space.s) {
            Text("@")
                .foregroundStyle(MonacoTheme.secondaryText)
                .accessibilityHidden(true)
            TextField(
                OnboardingCopy.usernamePrompt, text: $draft,
                prompt: Text(OnboardingCopy.usernamePrompt).foregroundStyle(MonacoTheme.secondaryText)
            )
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            .keyboardType(.asciiCapable)
            .submitLabel(.continue)
            .focused($focused, equals: .handle)
            .onSubmit { Task { await save() } }
            .accessibilityLabel("Username")
            .accessibilityIdentifier("handle-step-field")
            if case .available = status {
                MonacoFieldCheck()
                    .padding(.trailing, MonacoTheme.Space.s)
                    .accessibilityElement(children: .ignore)
                    .accessibilityLabel(statusLabel)
                    .accessibilityIdentifier("handle-step-status")
            } else if !draft.isEmpty {
                MonacoClearButton { draft = "" }
            }
        }
        .monacoLargeField(isFocused: focused == .handle, isInvalid: isInvalid, focus: { focused = .handle })
        .monacoPrivate()
        .disabled(isSaving)
    }

    private func problem(_ text: String) -> some View {
        Text(text)
            .font(MonacoTheme.Typo.subhead)
            .foregroundStyle(MonacoTheme.loss)
            .fixedSize(horizontal: false, vertical: true)
            .padding(.horizontal, MonacoTheme.Space.titleGap)
    }

    private var isInvalid: Bool {
        if case .unavailable = status { return true }
        return false
    }

    private var showsStatusLine: Bool {
        switch status {
        case .idle: HandleInput.isShortButValid(HandleInput.normalize(draft))
        case .available: false
        case .checking, .unavailable, .slowDown, .failed: true
        }
    }

    private var statusLine: some View {
        HStack(alignment: .center, spacing: MonacoTheme.Space.xs) {
            switch status {
            case .idle:
                Text(HandleCopy.invalid).foregroundStyle(MonacoTheme.secondaryText)
            case .checking:
                ProgressView().controlSize(.mini)
                Text(HandleCopy.checking).foregroundStyle(MonacoTheme.secondaryText)
            case .available:
                EmptyView()
            case .unavailable(_, let reason):
                Text(reason.message(changeableAt: profile?.handleChangeableAt))
                    .foregroundStyle(reason == .tooSoon ? MonacoTheme.secondaryText : MonacoTheme.loss)
            case .slowDown:
                Text(HandleCopy.slowDown).foregroundStyle(MonacoTheme.secondaryText)
            case .failed:
                Text(HandleCopy.checkFailed).foregroundStyle(MonacoTheme.loss)
                Button {
                    Task { await checker.retry() }
                } label: {
                    Text(HandleCopy.tryAgain).font(MonacoTheme.Typo.subhead)
                }
                .buttonStyle(.monacoText)
                .accessibilityIdentifier("handle-step-try-again")
            }
        }
        .font(MonacoTheme.Typo.subhead)
        .fixedSize(horizontal: false, vertical: true)
        .padding(.horizontal, MonacoTheme.Space.titleGap)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(statusLabel)
        .accessibilityIdentifier("handle-step-status")
    }

    private var continueButton: some View {
        Button {
            Task { await save() }
        } label: {
            SubmitLabel(isWorking: isSaving, idle: OnboardingCopy.continueLabel, working: HandleCopy.saving)
        }
        .buttonStyle(.monacoPrimary)
        .disabled(!canContinue)
        .accessibilityValue(!canContinue && !isSaving ? "Unavailable" : "")
        .accessibilityIdentifier("onboarding-handle-step-continue")
    }

    private func save() async {
        guard canContinue, let handle = claimable else { return }
        isSaving = true
        defer { isSaving = false }
        guard await saveName() else { return }
        do {
            session.profile = try await sessions.setHandle(handle, submission: submission(for: "handle:\(handle)"))
            onContinue()
        } catch {
            switch HandleSaveFailure(APIError(error)) {
            case .inline(let reason):
                status = .unavailable(handle, reason)
            case .toast(let message):
                toasts.current = MonacoToast(message: message)
            }
        }
    }

    private func saveName() async -> Bool {
        switch await session.updateDisplayName(
            name, auth: environment.auth, optimistic: false, submission: submission(for: "name:\(name)"))
        {
        case .saved, .unchanged:
            return true
        case .failed(let message):
            nameProblem = message
            return false
        }
    }

    private func submission(for key: String) -> IdempotentSubmission {
        let submission = submissions[key] ?? IdempotentSubmission()
        submissions[key] = submission
        return submission
    }

    private var statusLabel: String {
        switch status {
        case .idle: HandleInput.isShortButValid(HandleInput.normalize(draft)) ? HandleCopy.invalid : ""
        case .checking: HandleCopy.checking
        case .available(let handle): "@\(handle) is available"
        case .unavailable(_, let reason): reason.message(changeableAt: profile?.handleChangeableAt)
        case .slowDown: HandleCopy.slowDown
        case .failed: HandleCopy.checkFailed
        }
    }
}

#if DEBUG
enum HandleSampleScenario: String, CaseIterable {
    case firstRun
    case available
    case taken
    case revoked
    case checking
    case checkFailed
    case saving

    static func matching(_ arguments: [String]) -> HandleSampleScenario? {
        guard let flag = arguments.firstIndex(of: "-MonacoHandleSample"), arguments.indices.contains(flag + 1)
        else { return nil }
        return HandleSampleScenario(rawValue: arguments[flag + 1])
    }

    var answer: HandlePreviewAnswer {
        switch self {
        case .firstRun, .available, .revoked: .available
        case .taken: .taken
        case .checking: .checking
        case .checkFailed: .checkFailed
        case .saving: .saving
        }
    }

    var draft: String {
        switch self {
        case .firstRun, .revoked: ""
        case .available, .taken, .checking, .checkFailed, .saving: "loganbuilds"
        }
    }

    var name: String { self == .firstRun ? "" : "Logan Norman" }
}

final class HandleSampleHarnessEntry: SampleHarnessEntry {
    @MainActor
    override class func root(arguments: [String], auth _: PrivyAuthService) -> AnyView? {
        guard let scenario = HandleSampleScenario.matching(arguments) else { return nil }
        return AnyView(HandleSampleHarness(scenario: scenario))
    }
}

private struct HandleSampleHarness: View {
    let scenario: HandleSampleScenario
    @State private var session = AppSessionStore()

    var body: some View {
        NavigationStack {
            HandleStepView(
                sessions: .handlePreview(scenario.answer),
                name: scenario.name,
                draft: scenario.draft,
                continuesWhenAvailable: scenario == .saving
            )
        }
        .environment(session)
        .onAppear {
            var profile = SessionProfile(Components.Schemas.Me.sample)
            profile.handle = nil
            profile.displayName = scenario.name
            profile.authState = scenario == .revoked ? .awaitingPhone : .created
            session.isLoading = false
            session.profile = profile
        }
    }
}

#endif
