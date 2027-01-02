import MonacoAPI
import MonacoCore
import PhotosUI
import SwiftUI

enum CabalRulesCopy {
    static let namePlaceholder = "Name your cabal"
    static let nameLabel = "Cabal name"
    static let createPickedCaption = "Only you vote until you add people in Cabal settings."
    static let joinTitle = "Who can join"
    static let votersTitle = "Who votes"
    static let thresholdTitle = "To pass"
    static let expiryTitle = "Votes stay open"
    static let moreThanHalf = "More than half"
    static let coverChange = "Change"
    static let create = "Create"
    static let creating = "Creating…"
    static let created = "Cabal created."
    static let createdWithoutCover = "Cabal created. The cover didn't upload. Add it from Cabal details."
    static let createFailed = "Couldn't create your cabal. Your choices are still here."

    static func passes(_ threshold: CabalThreshold) -> String {
        threshold == .majority ? moreThanHalf : threshold.label
    }

    static var auditedStrings: [String] {
        [
            namePlaceholder, nameLabel, createPickedCaption, joinTitle, votersTitle, thresholdTitle, expiryTitle,
            coverChange, create, creating, created, createdWithoutCover, createFailed,
        ]
            + CabalJoinPolicy.allCases.flatMap { [$0.label, $0.caption] }
            + CabalVoterMode.allCases.flatMap { [$0.label, $0.caption] }
            + CabalThreshold.allCases.flatMap { [passes($0), $0.caption] }
            + CabalProposalExpiry.allCases.flatMap { [$0.label, $0.caption] }
            + [CreateCabalForm.NameProblem.tooShort, .tooLong, .invalid].compactMap(\.message)
    }
}

extension CreateCabalForm.NameProblem {
    var isHard: Bool { self == .tooLong || self == .invalid }
}

struct CreateGroupView: View {
    @Environment(AppEnvironment.self) private var environment: AppEnvironment?
    @Environment(ToastCenter.self) private var toasts: ToastCenter?

    private let injectedActions: CabalsActionSource?
    private let onCreated: ((Components.Schemas.Cabal) -> Void)?
    private let autofocus: Bool

    @State private var form: CreateCabalForm
    @State private var submission = IdempotentSubmission()
    @State private var isCreating: Bool
    @State private var submitFailed: Bool
    @State private var pickedCover: PhotosPickerItem?
    @State private var coverImage: UIImage?
    @State private var coverUpload: ProfilePhotoUploadPreparer.Prepared?
    @State private var barTop: CGFloat = 0
    @FocusState private var isNaming: Bool

    private static let coverSeed = "new-cabal"
    private static let changeBottom: CGFloat = 96
    private static let dome: CGFloat = 44

    init(
        actions: CabalsActionSource? = nil,
        onCreated: ((Components.Schemas.Cabal) -> Void)? = nil,
        form: CreateCabalForm = CreateCabalForm(),
        isCreating: Bool = false,
        submitFailed: Bool = false,
        autofocus: Bool = true
    ) {
        self.autofocus = autofocus
        self.injectedActions = actions
        self.onCreated = onCreated
        _form = State(initialValue: form)
        _isCreating = State(initialValue: isCreating)
        _submitFailed = State(initialValue: submitFailed)
    }

    private var actions: CabalsActionSource? {
        if let injectedActions { return injectedActions }
        guard let environment else { return nil }
        return LiveCabalsActionSource(auth: environment.auth, api: environment.api)
    }

    var body: some View {
        ScrollView {
            VStack(spacing: MonacoTheme.Space.sm) {
                cover
                    .padding(.top, -barTop)
                nameField
                    .padding(.top, -CabalBannerMetrics.tallNameOverlap)
                rules
                if form.voterMode == .picked {
                    Text(CabalRulesCopy.createPickedCaption)
                        .font(MonacoTheme.Typo.subhead)
                        .foregroundStyle(MonacoTheme.secondaryText)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(.horizontal, MonacoTheme.Space.gutter)
                        .accessibilityIdentifier("create-rule-voters-pick")
                }
                if submitFailed {
                    MonacoNotice(.error, message: CabalRulesCopy.createFailed)
                        .padding(.horizontal, MonacoTheme.Space.gutter)
                        .accessibilityIdentifier("create-group-failed")
                }
            }
            .disabled(isCreating)
            .padding(.bottom, MonacoTheme.Space.m)
        }
        .scrollDismissesKeyboard(.interactively)
        .monacoCanvas()
        .navigationBarTitleDisplayMode(.inline)
        .monacoTabBarHidden()
        .onGeometryChange(for: CGFloat.self) {
            $0.safeAreaInsets.top
        } action: {
            barTop = $0
        }
        .safeAreaInset(edge: .bottom) {
            BottomCTA {
                Button {
                    Task { await create() }
                } label: {
                    SubmitLabel(isWorking: isCreating, idle: CabalRulesCopy.create, working: CabalRulesCopy.creating)
                }
                .buttonStyle(.monacoPrimary)
                .disabled(isCreating || form.input == nil || actions == nil)
                .accessibilityIdentifier("create-group-submit")
            }
        }
        .onAppear { isNaming = autofocus }
        .onChange(of: form) { _, _ in
            submission = IdempotentSubmission()
            submitFailed = false
        }
        .onChange(of: pickedCover) { _, item in
            guard let item else { return }
            Task { await prepareCover(item) }
        }
    }

    private var cover: some View {
        CabalCover(cabalId: Self.coverSeed, tint: .forGroupId(Self.coverSeed), pictureURL: nil, style: .bannerTall)
            .showing(coverImage)
            .overlay(alignment: .bottomTrailing) {
                PhotosPicker(selection: $pickedCover, matching: .images, photoLibrary: .shared()) {
                    Label(CabalRulesCopy.coverChange, systemImage: MonacoIcon.camera.symbol)
                }
                .buttonStyle(.monacoCompact)
                .contextMenu {
                    if coverImage != nil {
                        Button(role: .destructive) {
                            removeCover()
                        } label: {
                            Label("Remove photo", systemImage: MonacoIcon.trash.symbol)
                        }
                    }
                }
                .padding(.trailing, MonacoTheme.Space.gutter)
                .padding(.bottom, Self.changeBottom)
                .accessibilityLabel("Change cover, \(coverImage == nil ? "none" : "chosen")")
                .accessibilityIdentifier("create-cover-picker")
            }
    }

    private var nameField: some View {
        VStack(spacing: MonacoTheme.Space.xs) {
            TextField(
                "", text: $form.name,
                prompt: Text(CabalRulesCopy.namePlaceholder).foregroundStyle(MonacoTheme.secondaryText)
            )
            .font(MonacoTheme.Typo.nameplate)
            .foregroundStyle(MonacoTheme.primaryText)
            .tint(MonacoTheme.primaryText)
            .multilineTextAlignment(.center)
            .textInputAutocapitalization(.words)
            .autocorrectionDisabled()
            .submitLabel(.done)
            .focused($isNaming)
            .onSubmit { isNaming = false }
            .minimumScaleFactor(0.5)
            .accessibilityLabel(CabalRulesCopy.nameLabel)
            .accessibilityIdentifier("create-group-name")
            if let problem = nameProblemMessage {
                Text(problem)
                    .font(MonacoTheme.Typo.subhead)
                    .foregroundStyle(isHardProblem ? MonacoTheme.loss : MonacoTheme.secondaryText)
                    .accessibilityIdentifier("create-group-name-problem")
            }
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
    }

    private var rules: some View {
        VStack(spacing: 0) {
            rule(
                CabalRulesCopy.joinTitle, icon: .lock, options: CabalJoinPolicy.allCases, selection: $form.joinPolicy,
                identifier: "create-rule-join"
            ) { $0.label }
            rule(
                CabalRulesCopy.votersTitle, icon: .pair, options: CabalVoterMode.allCases, selection: $form.voterMode,
                identifier: "create-rule-voters"
            ) { $0.label }
            rule(
                CabalRulesCopy.thresholdTitle, icon: .check, options: CabalThreshold.allCases,
                selection: $form.threshold, identifier: "create-rule-threshold", label: CabalRulesCopy.passes)
            rule(
                CabalRulesCopy.expiryTitle, icon: .clock, options: CabalProposalExpiry.allCases,
                selection: $form.expiry, identifier: "create-rule-expiry", isLast: true
            ) { $0.label }
        }
    }

    private func rule<Option: Hashable>(
        _ title: String, icon: MonacoIcon, options: [Option], selection: Binding<Option>, identifier: String,
        isLast: Bool = false, label: @escaping (Option) -> String
    ) -> some View {
        Menu {
            Picker(title, selection: selection) {
                ForEach(options, id: \.self) { Text(label($0)).tag($0) }
            }
            .pickerStyle(.inline)
        } label: {
            MonacoRow(title: title, chevron: true, isLast: isLast) {
                MonacoDome(size: Self.dome) { Image(monaco: icon).font(MonacoTheme.Typo.headline) }
                    .accessibilityHidden(true)
            } trailing: {
                Text(label(selection.wrappedValue))
                    .font(MonacoTheme.Typo.body)
                    .foregroundStyle(MonacoTheme.secondaryText)
            }
        }
        .buttonStyle(.monacoRow)
        .accessibilityLabel(title)
        .accessibilityValue(label(selection.wrappedValue))
        .accessibilityIdentifier(identifier)
    }

    private var nameProblemMessage: String? {
        guard !form.name.isEmpty else { return nil }
        return form.nameProblem?.message
    }

    private var isHardProblem: Bool {
        !form.name.isEmpty && form.nameProblem?.isHard == true
    }

    private func prepareCover(_ item: PhotosPickerItem) async {
        defer { pickedCover = nil }
        guard let data = try? await item.loadTransferable(type: Data.self) else {
            toasts?.current = MonacoToast(message: "Couldn't read that picture.", isSuccess: false)
            return
        }
        switch await ProfilePhotoUploadPreparer.prepared(from: data) {
        case .success(let prepared):
            coverUpload = prepared
            coverImage = UIImage(data: prepared.data)
        case .failure(let failure):
            toasts?.current = MonacoToast(message: failure.memberMessage, isSuccess: false)
        }
    }

    private func removeCover() {
        coverUpload = nil
        coverImage = nil
    }

    private func create() async {
        guard !isCreating, let input = form.input, let actions else { return }
        isCreating = true
        submitFailed = false
        defer { isCreating = false }
        do {
            let cabal = try await actions.createCabal(input, submission: submission)
            if await uploadCover(for: cabal) {
                toasts?.current = MonacoToast(message: CabalRulesCopy.createdWithoutCover, isSuccess: false)
            } else {
                toasts?.show(success: CabalRulesCopy.created)
            }
            if let onCreated {
                onCreated(cabal)
            } else {
                showCreated(cabal)
            }
            Task { await environment?.pushPrePrompt.noteCabalJoined(after: toasts) }
        } catch {
            submitFailed = true
            toasts?.show(APIError(error))
        }
    }

    private func uploadCover(for cabal: Components.Schemas.Cabal) async -> Bool {
        guard let coverUpload, let environment else { return false }
        let editor = CabalPictureEditor(
            groupId: cabal.id, pictureUrl: nil, writer: LiveCabalPictureWriter(api: environment.api))
        switch await editor.setPicture(imageData: coverUpload.data, mimeType: coverUpload.mimeType) {
        case .saved: return false
        case .failed: return true
        }
    }

    private func showCreated(_ cabal: Components.Schemas.Cabal) {
        guard let navigator = environment?.navigator else { return }
        let created: AnyAppRoute = AnyAppRoute(CabalRoute(id: cabal.id, tab: .portfolio))
        navigator.selectedTab = .cabals
        navigator.cabalsPath = navigator.cabalsPath.filter { $0 != AnyAppRoute(CreateCabalRoute()) } + [created]
    }
}

#if DEBUG
#Preview {
    NavigationStack {
        CreateGroupView(actions: CabalsTabSampleData.Actions())
    }
}
#endif
