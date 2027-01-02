import MonacoAPI
import MonacoAnalytics
import MonacoCore
import SwiftUI

enum CashOutNoteCopy {
    static let title = "Before you cash out"
    static let proceeds =
        "Selling assets to fill this request can change what you receive. "
        + "The final amount is known when the request settles, and no arrival time is promised."
    static let destination = "The money goes to your cash. You stay in the cabal."
}

struct CashOutView: View {
    let cabalID: String

    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @Environment(\.dismiss) private var dismiss
    @State private var selectedID: String
    @State private var sources: FundSourceListModel?
    @State private var model: CashOutModel?
    @State private var amountText = ""
    @State private var startedJob: CashOutJob?
    @State private var confirmingLeave = false

    init(cabalID: String) {
        self.cabalID = cabalID
        _selectedID = State(initialValue: cabalID)
    }

    private var preview: CashOutPreview? { model?.preview }

    private var enteredMicros: Int64 {
        let typed = AmountText.micros(amountText) ?? 0
        return preview?.entered(typedMicros: typed) ?? typed
    }

    var body: some View {
        CashOutContent(
            model: model,
            cabalID: selectedID,
            cabalName: sources?.row(for: selectedID)?.name,
            sources: sources?.rows ?? [],
            runningJob: environment.cashOuts.job(for: selectedID),
            startedJob: startedJob,
            settledNotice: settledNotice,
            amountText: $amountText,
            onSubmit: requestSubmit,
            onFund: {
                environment.navigator.open(
                    FundRoute(cabalID: selectedID, cabalName: sources?.row(for: selectedID)?.name),
                    in: environment.navigator.selectedTab)
            },
            onActivity: { environment.navigator.open(AccountActivityRoute(), in: environment.navigator.selectedTab) },
            onPick: pick,
            onRetry: { startedJob = nil },
            onClose: { dismiss() }
        )
        .monacoTabBarHidden()
        .analyticsScreen("cash_out", step: .cashOut(.cashOutOpened))
        .task(id: selectedID) {
            let model =
                self.model
                ?? CashOutModel(
                    cabalID: selectedID, api: environment.api, hints: environment.hints,
                    submission: environment.moneySubmission(slot: CashOutModel.slot(cabalID: selectedID)))
            self.model = model
            await model.load()
            await model.observe()
        }
        .task {
            let sources = self.sources ?? FundSourceListModel(api: environment.api)
            self.sources = sources
            await sources.load()
        }
        .onChange(of: environment.cashOuts.job(for: selectedID), initial: true) { _, job in
            if let job { startedJob = job }
        }
        .onScreenVisibilityChange { model?.setVisible($0) }
        .confirmationDialog(
            CashOutAmountRule.leavePrompt(sliceMicros: preview?.sliceMicros ?? 0),
            isPresented: $confirmingLeave, titleVisibility: .visible
        ) {
            Button("Leave anyway", role: .destructive) { Task { await submit() } }
                .accessibilityIdentifier("cash-out-leave-confirm")
            Button("Cancel", role: .cancel) {}
                .accessibilityIdentifier("cash-out-leave-cancel")
        }
    }

    private func pick(_ id: String) {
        guard id != selectedID else { return }
        model = nil
        startedJob = nil
        amountText = ""
        selectedID = id
    }

    private func requestSubmit() {
        if preview?.needsLeaveConfirmation(enteredMicros: enteredMicros) == true {
            confirmingLeave = true
        } else {
            Task { await submit() }
        }
    }

    private var settledNotice: CashOutNotice? {
        let shown = CashOutContent.shownJob(started: startedJob, running: environment.cashOuts.job(for: selectedID))
        guard let shown, let notice = environment.cashOuts.notice, notice.jobID == shown.id else {
            return nil
        }
        return notice
    }

    private func submit() async {
        guard let model else { return }
        switch await model.submit(enteredMicros: enteredMicros) {
        case .started(let job):
            environment.cashOuts.track(job)
            Haptics.success()
            toasts.show(success: job.startedToast)
            startedJob = job
        case .refused(let message):
            toasts.current = MonacoToast(message: message)
        case nil:
            break
        }
    }
}

struct CashOutContent: View {
    let model: CashOutModel?
    var cabalID = ""
    var cabalName: String?
    var sources: [FundSourceRow] = []
    var failure: APIError?
    let runningJob: CashOutJob?
    var startedJob: CashOutJob?
    var settledNotice: CashOutNotice?
    @Binding var amountText: String
    let onSubmit: () -> Void
    let onFund: () -> Void
    var onActivity: () -> Void = {}
    var onPick: (String) -> Void = { _ in }
    var onRetry: () -> Void = {}
    var onClose: () -> Void = {}

    @State private var showsNote = false
    @State private var showsSources = false

    static let presets: [AmountPreset] = [
        .fraction(0.25, label: "25%"), .fraction(0.5, label: "50%"), .fraction(0.75, label: "75%"),
        .fraction(1, label: "All"),
    ]

    static func shownJob(started: CashOutJob?, running: CashOutJob?) -> CashOutJob? {
        started ?? running
    }

    static func canEnterAmount(_ preview: CashOutPreview) -> Bool {
        preview.pause == nil && preview.hasStake
    }

    private var name: String { cabalName ?? FundSourceCopy.fallbackName }

    private var state: LoadState<CashOutPreview> {
        if let failure { return .failed(failure) }
        return model?.state ?? .loading
    }

    private var isSubmitting: Bool { model?.isSubmitting ?? false }

    private var showsBar: Bool {
        guard Self.shownJob(started: startedJob, running: runningJob) != nil else { return false }
        guard let settledNotice else { return true }
        return settledNotice.isSuccess || settledNotice.isPartial
    }

    var body: some View {
        Group {
            if let shown = Self.shownJob(started: startedJob, running: runningJob) {
                outcome(shown)
            } else {
                form
            }
        }
        .navigationTitle("Cash out")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar(showsBar ? .automatic : .hidden, for: .navigationBar)
        .navigationBarBackButtonHidden(!showsBar)
        .sheet(isPresented: $showsNote) { CashOutNoteSheet() }
        .sheet(isPresented: $showsSources) {
            FundSourcePicker(rows: sources, selectedID: cabalID) { id in
                showsSources = false
                onPick(id)
            }
        }
    }

    @ViewBuilder private var form: some View {
        switch state {
        case .idle, .loading:
            page {
                AmountEntrySkeleton()
                    .accessibilityIdentifier("cash-out-loading")
            }
        case .failed:
            page {
                MoneyLoadFailure(identifier: "cash-out-error") {
                    Task { await model?.load() }
                }
            }
        case .loaded(let preview) where !preview.hasStake:
            page {
                EmptyState(
                    title: "Nothing to cash out yet",
                    message: "Fund this cabal first. Your share shows up here.",
                    actionTitle: "Fund this cabal",
                    systemImage: "tray",
                    action: onFund
                )
                .accessibilityIdentifier("cash-out-empty")
            }
        case .loaded(let preview):
            keypad(preview)
        }
    }

    private func page(@ViewBuilder content: () -> some View) -> some View {
        ScrollView {
            content()
                .padding(.horizontal, MonacoTheme.Space.gutter)
                .padding(.top, MonacoTheme.Space.s)
        }
        .scrollBounceBehavior(.basedOnSize)
        .safeAreaInset(edge: .top, spacing: 0) {
            MonacoGlassButton(systemImage: "xmark", accessibilityLabel: "Close", action: onClose)
                .accessibilityIdentifier("cash-out-close")
                .frame(maxWidth: .infinity, alignment: .trailing)
                .padding(.horizontal, MonacoTheme.Space.gutter)
        }
        .monacoCanvas()
    }

    private func keypad(_ preview: CashOutPreview) -> some View {
        let typed = preview.canOnlyCashOutAll ? sliceText(preview) : amountText
        let entered = preview.entered(typedMicros: AmountText.micros(typed) ?? 0)
        let verdict = preview.verdict(enteredMicros: entered)
        return AmountKeypadScreen(
            amountText: preview.canOnlyCashOutAll ? .constant(typed) : $amountText,
            state: keypadState(preview, verdict: verdict, typed: typed, entered: entered),
            line: AmountKeypadLine(
                text: CashOutAmountRule.line(
                    for: verdict, enteredMicros: entered, sliceMicros: preview.sliceMicros,
                    minimumMicros: preview.minMicros, cabalName: name),
                info: { showsNote = true }),
            presets: Self.presets,
            max: AmountText.dollars(micros: preview.sliceMicros),
            emptySlot: preview.pause == nil ? "Enter an amount" : "",
            action: action(preview, verdict: verdict, entered: entered),
            onClose: onClose,
            onSource: isSubmitting ? nil : { showsSources = true },
            source: { sourcePill(preview) },
            header: {
                if let pause = preview.pause {
                    CabalPauseRow(pause: pause)
                }
            }
        )
    }

    private func sliceText(_ preview: CashOutPreview) -> String {
        AmountText.plain(AmountText.roundDownToCents(AmountText.dollars(micros: preview.sliceMicros)))
    }

    private func keypadState(
        _ preview: CashOutPreview, verdict: CashOutAmountRule.Verdict, typed: String, entered: Int64
    ) -> AmountKeypadState {
        if verdict == .overSlice {
            return .invalid(
                limitLine: FundCabalCopy.limitLine(
                    availableMicros: preview.sliceMicros, overMicros: entered - preview.sliceMicros),
                slot: FundCabalCopy.slotHint(availableMicros: preview.sliceMicros))
        }
        return typed.isEmpty ? .empty : .typed
    }

    private func action(
        _ preview: CashOutPreview, verdict: CashOutAmountRule.Verdict, entered: Int64
    ) -> AmountKeypadAction? {
        guard Self.canEnterAmount(preview) else { return nil }
        return AmountKeypadAction(
            title: CashOutAmountRule.submitTitle(
                for: verdict, enteredMicros: entered, sliceMicros: preview.sliceMicros),
            isWorking: isSubmitting, isEnabled: model?.maySubmit(enteredMicros: entered) ?? false,
            keepsOpen: isSubmitting, perform: onSubmit)
    }

    @ViewBuilder
    private func sourcePill(_ preview: CashOutPreview) -> some View {
        CabalMark(
            groupId: cabalID, name: name, size: FundPillMetrics.crest,
            pictureUrl: sources.first { $0.id == cabalID }?.pictureURL)
        Text(name)
            .font(MonacoTheme.Typo.headline)
            .foregroundStyle(MonacoTheme.primaryText)
            .monacoPrivate()
        Text(CashOutNotice.dollars(preview.sliceMicros))
            .font(MonacoTheme.Typo.subhead)
            .foregroundStyle(MonacoTheme.secondaryText)
            .monacoPrivate()
    }

    @ViewBuilder
    private func outcome(_ job: CashOutJob) -> some View {
        let rows = { (status: String) in
            var rows = [
                MoneyKeyRow(label: "From", value: .words(cabalName ?? "This cabal")),
                MoneyKeyRow(label: "To", value: .words("Your cash")),
            ]
            if job.payoutMicros > 0 {
                rows.append(
                    MoneyKeyRow(
                        label: "Requested value",
                        value: .data(UsdAmountFormatter.format(flooredMicros: job.payoutMicros))))
            }
            rows.append(MoneyKeyRow(label: "Status", value: .words(status)))
            return rows
        }
        if let settledNotice, let message = settledNotice.partialMessage(requestedMicros: job.payoutMicros),
            let raised = settledNotice.raisedMicros
        {
            MoneyOutcome(
                tone: .pending, title: "Cash-out partly done", message: message,
                rows: partialRows(job, raisedMicros: raised), identifier: "cash-out-progress"
            ) {
                Button("View activity", action: onActivity).buttonStyle(.monacoPrimary)
            }
        } else if let settledNotice, settledNotice.isSuccess {
            MoneyOutcome(
                tone: .done, title: "Cash-out complete",
                message: "Settled proceeds are now in your cash balance.", rows: rows("Completed"),
                identifier: "cash-out-progress"
            ) {
                Button("View activity", action: onActivity).buttonStyle(.monacoPrimary)
            }
        } else if let settledNotice {
            MoneyFailure(
                message: settledNotice.failureMessage(cabalName: name), onRetry: onRetry,
                onClose: onClose)
        } else {
            MoneyOutcome(
                tone: .pending, title: "Cash-out requested",
                message: "Your share redemption is processing. Final proceeds will appear when it settles.",
                rows: rows("Processing"),
                notice: "Timing and final proceeds depend on the cabal's holdings and execution.",
                identifier: "cash-out-progress"
            ) {
                Button("View activity", action: onActivity).buttonStyle(.monacoPrimary)
            }
        }
    }
}

extension CashOutContent {
    private func partialRows(_ job: CashOutJob, raisedMicros: Int64) -> [MoneyKeyRow] {
        [
            MoneyKeyRow(label: "From", value: .words(cabalName ?? "This cabal")),
            MoneyKeyRow(label: "To", value: .words("Your cash")),
            MoneyKeyRow(
                label: "Requested value", value: .data(UsdAmountFormatter.format(flooredMicros: job.payoutMicros))),
            MoneyKeyRow(label: "Cashed out", value: .data(UsdAmountFormatter.format(flooredMicros: raisedMicros))),
            MoneyKeyRow(label: "Status", value: .words("Partly done")),
        ]
    }
}

struct CashOutNoteSheet: View {
    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.sm) {
            Text(CashOutNoteCopy.proceeds)
            Text(CashOutNoteCopy.destination)
        }
        .font(MonacoTheme.Typo.subhead)
        .foregroundStyle(MonacoTheme.secondaryText)
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .padding(.bottom, MonacoTheme.Space.m)
        .frame(maxWidth: .infinity, alignment: .leading)
        .monacoFittedSheet(title: CashOutNoteCopy.title, showsClose: true)
    }
}

#if DEBUG
final class CashOutSampleHarnessEntry: SampleHarnessEntry {
    @MainActor
    override class func root(arguments: [String], auth _: PrivyAuthService) -> AnyView? {
        guard let flag = arguments.firstIndex(of: "-cashOutHarness") else { return nil }
        let mode = arguments.indices.contains(flag + 1) ? arguments[flag + 1] : "slice"
        let amount = arguments.indices.contains(flag + 2) ? arguments[flag + 2] : ""
        return AnyView(CashOutHarnessScreen(mode: mode, amountText: amount))
    }
}

private struct CashOutHarnessScreen: View {
    let mode: String
    @State var amountText: String

    @State private var model: CashOutModel?

    private var preview: Components.Schemas.CashOutPreview {
        switch mode {
        case "none": .sampleNoStake
        case "small": .sampleSmallStake
        case "paused": .sampleOpsPause
        case "deposit": .sampleDepositPause
        default:
            .init(sliceMicros: "7000000000", shareUnits: "7000000000", minMicros: "100000", pause: nil)
        }
    }

    private var startedJob: CashOutJob? {
        switch mode {
        case "selling", "processing", "completed", "failed":
            CashOutJob(
                id: "j", cabalID: "c", status: mode == "completed" ? .completed : .selling, payoutMicros: 250_000_000,
                resultCode: nil)
        default: nil
        }
    }

    private var settledNotice: CashOutNotice? {
        switch mode {
        case "completed": startedJob?.outcome
        case "failed": CashOutNotice(jobID: "j", message: "", isSuccess: false)
        default: nil
        }
    }

    private var failure: APIError? {
        mode == "error" ? .transport(URLError(.notConnectedToInternet)) : nil
    }

    var body: some View {
        NavigationStack {
            CashOutContent(
                model: model, cabalID: Components.Schemas.CabalRef.sampleACCapital.id,
                cabalName: Components.Schemas.CabalRef.sampleACCapital.name, failure: failure, runningJob: nil,
                startedJob: startedJob, settledNotice: settledNotice, amountText: $amountText, onSubmit: {}, onFund: {}
            )
            .task {
                let created = model ?? CashOutModel.preview(preview)
                model = created
                await created.load()
            }
        }
        .tint(MonacoTheme.ink)
    }
}
#endif
