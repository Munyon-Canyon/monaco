import MonacoReferrals
import SwiftUI

nonisolated struct JoinCabalRoute: AppRoute {
    @MainActor func destination() -> some View {
        JoinCabalView()
    }
}

struct JoinCabalView: View {
    private static let fieldHeight: CGFloat = 60

    @State private var link: String
    @State private var isRefused: Bool
    @FocusState private var isFocused: Bool
    @Environment(AppEnvironment.self) private var environment

    init(link: String = "", isRefused: Bool = false) {
        _link = State(initialValue: link)
        _isRefused = State(initialValue: isRefused)
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: MonacoTheme.Space.l) {
                Text("Paste your\ninvite link.")
                    .font(MonacoTheme.Typo.nameplate)
                    .foregroundStyle(MonacoTheme.primaryText)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityAddTraits(.isHeader)
                VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
                    field
                    if isRefused {
                        Text(JoinLinkCopy.refusal)
                            .font(MonacoTheme.Typo.subhead)
                            .foregroundStyle(MonacoTheme.loss)
                            .accessibilityIdentifier("join-link-refused")
                    }
                }
            }
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .padding(.top, MonacoTheme.Space.m)
        }
        .scrollDismissesKeyboard(.interactively)
        .monacoCanvas()
        .navigationBarTitleDisplayMode(.inline)
        .monacoTabBarHidden()
        .safeAreaInset(edge: .bottom) {
            BottomCTA {
                Button("Join", action: join)
                    .buttonStyle(.monacoPrimary)
                    .disabled(link.isEmpty)
                    .accessibilityIdentifier("join-link-submit")
            }
        }
        .onAppear { isFocused = true }
        .onChange(of: link) { isRefused = false }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("join-link-page")
    }

    private var field: some View {
        HStack(spacing: MonacoTheme.Space.s) {
            TextField(
                "", text: $link, prompt: Text("Invite link").foregroundStyle(MonacoTheme.secondaryText)
            )
            .font(MonacoTheme.Typo.headline)
            .foregroundStyle(MonacoTheme.primaryText)
            .tint(MonacoTheme.primaryText)
            .keyboardType(.URL)
            .textContentType(.URL)
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            .submitLabel(.join)
            .onSubmit(join)
            .focused($isFocused)
            .accessibilityLabel("Invite link")
            .accessibilityIdentifier("join-link-field")
            PasteButton(payloadType: URL.self) { urls in
                guard let pasted = urls.first else { return }
                Task { @MainActor in link = pasted.absoluteString }
            }
            .labelStyle(.titleOnly)
            .buttonBorderShape(.capsule)
            .tint(MonacoTheme.surfaceSunken)
            .accessibilityIdentifier("join-link-paste")
        }
        .padding(.leading, MonacoTheme.Space.m)
        .padding(.trailing, MonacoTheme.Space.s)
        .frame(minHeight: Self.fieldHeight)
        .monacoCarved(in: RoundedRectangle(cornerRadius: MonacoTheme.Radius.inner, style: .continuous))
    }

    private func join() {
        guard let url = JoinLinkCopy.url(from: link) else {
            isRefused = !link.isEmpty
            return
        }
        Task { await DeepLinkRouter.handle(url, navigator: environment.navigator) }
    }
}
