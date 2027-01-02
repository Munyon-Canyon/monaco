import MonacoAPI
import MonacoCore
import SwiftUI

enum CabalActionsSlot: CabalSection {
    static let isLive = true

    static func body(for context: CabalContext) -> some View {
        CabalActionsLive(cabalID: context.cabalID)
    }
}

struct CabalActionsLive: View {
    let cabalID: String

    @Environment(AppEnvironment.self) private var environment
    @Environment(\.cabalRetry) private var retry
    @Environment(\.cabalModel) private var cabalModel
    @State private var model: CabalActionsModel?

    init(cabalID: String, model: CabalActionsModel? = nil) {
        self.cabalID = cabalID
        _model = State(initialValue: model)
    }

    var body: some View {
        CabalActionsRow(model: model, retry: { retry.retry?() }) { route in
            environment.navigator.open(route, in: environment.navigator.selectedTab)
        }
        .onChange(of: cabalModel?.cabal, initial: true) { _, cabal in
            guard let cabal else { return }
            preparedModel().apply(cabal)
        }
        .onChange(of: cabalModel?.failureTick) { _, _ in
            guard cabalModel?.cabal == nil, let error = cabalModel?.lastError else { return }
            preparedModel().fail(error)
        }
        .task(id: retry.tick) {
            let model = preparedModel()
            guard cabalModel == nil else { return }
            await model.load()
            await model.observe()
        }
    }

    private func preparedModel() -> CabalActionsModel {
        if let model { return model }
        let created = CabalActionsModel(cabalID: cabalID, api: environment.api, hints: environment.hints)
        model = created
        return created
    }
}

struct CabalActionsRow: View {
    let model: CabalActionsModel?
    let retry: () -> Void
    let open: (any AppRoute) -> Void

    @Environment(ToastCenter.self) private var toasts
    @Environment(\.cabalModel) private var cabalModel
    @Environment(\.cabalPotModel) private var potModel
    @Environment(\.accountRestricted) private var accountRestricted
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(AppEnvironment.self) private var environment

    var body: some View {
        content
            .onChange(of: model?.toast) { _, message in
                guard let model, let message else { return }
                toasts.current = MonacoToast(message: message)
                model.dismissToast()
            }
    }

    @ViewBuilder private var content: some View {
        CabalSetupReader { setup in
            if CabalSetup.isBare(setup) {
                Color.clear.frame(height: 0)
            } else {
                actionsContent
                    .padding(.horizontal, MonacoTheme.Space.gutter)
            }
        }
    }

    @ViewBuilder private var actionsContent: some View {
        switch model?.actions ?? .loading {
        case .loading:
            if cabalModel?.cabal?.me == nil, cabalModel?.cabal != nil {
                Color.clear.frame(height: 0)
            } else {
                SkeletonBlock(height: CabalStakeMetrics.skeletonHeight, radius: MonacoTheme.Radius.card)
                    .accessibilityHidden(true)
            }
        case .hidden:
            Color.clear.frame(height: 0)
        case .failed:
            MonacoErrorRow(
                thing: "the cabal actions", identifier: "cabal-actions-failed", inset: false, retry: retry)
        case .member:
            switch potModel?.state ?? .loading {
            case .loaded: if let model { stake(cabalID: model.cabalID) }
            case .failed: Color.clear.frame(height: 0)
            case .idle, .loading:
                SkeletonBlock(height: CabalStakeMetrics.skeletonHeight, radius: MonacoTheme.Radius.card)
                    .accessibilityHidden(true)
            }
        }
    }

    private var isReadOnly: Bool {
        cabalModel?.cabal.map { CabalClosedModel.isReadOnly($0.status) } ?? false
    }

    private func stake(cabalID: String) -> some View {
        let summary = potModel?.summary
        let share = summary?.shareMicros ?? 0
        return MonacoCard(style: .tight) {
            ViewThatFits(in: .horizontal) {
                if dynamicTypeSize < .xxxLarge {
                    HStack(spacing: MonacoTheme.Space.sm) {
                        stakeParts(cabalID: cabalID, share: share, summary: summary)
                    }
                }
                VStack(alignment: .leading, spacing: MonacoTheme.Space.sm) {
                    stakeParts(cabalID: cabalID, share: share, summary: summary)
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("cabal-stake")
    }

    @ViewBuilder
    private func stakeParts(cabalID: String, share: Int64, summary: CabalPotSummary?) -> some View {
        let profile = environment.sessionStore.profile
        HStack(spacing: MonacoTheme.Space.sm) {
            MonacoAvatar(
                photoURL: profile?.photoURL?.absoluteString, displayName: profile?.displayName ?? "",
                size: MonacoRowLayout.baseMarkSize, seed: environment.viewer?.userID)
            VStack(alignment: .leading, spacing: 0) {
                Text(CabalHeaderCopy.compactDollars(share))
                    .moneyFigure(.row)
                    .foregroundStyle(MonacoTheme.ink)
                    .lineLimit(1)
                    .monacoPrivateFigure()
                    .accessibilityIdentifier("cabal-share-value")
                Text(CabalCopy.yours(basisPoints: summary?.sliceBps ?? 0))
                    .font(MonacoTheme.Typo.subhead)
                    .foregroundStyle(MonacoTheme.secondaryText)
                    .monacoPrivate()
            }
            .accessibilityElement(children: .combine)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        HStack(spacing: MonacoTheme.Space.s) {
            if share > 0 {
                Button("Cash out") { open(CashOutRoute(cabalID: cabalID)) }
                    .buttonStyle(.monacoCompact)
                    .accessibilityIdentifier("cabal-treasury-cash-out")
            }
            if !accountRestricted && !isReadOnly {
                Button("Fund") { open(FundRoute(cabalID: cabalID, cabalName: cabalModel?.cabal?.name)) }
                    .buttonStyle(.monacoCompactProminent)
                    .accessibilityLabel(CabalCopy.fundTerm)
                    .accessibilityIdentifier("cabal-action-fund")
            }
        }
        .fixedSize(horizontal: true, vertical: false)
    }
}

enum CabalStakeMetrics {
    static let skeletonHeight: CGFloat = 76
}

#if DEBUG
final class CabalActionsSampleHarnessEntry: SampleHarnessEntry {
    @MainActor
    override class func root(arguments: [String], auth _: PrivyAuthService) -> AnyView? {
        guard let flag = arguments.firstIndex(of: "-cabalActionsHarness") else { return nil }
        let role = arguments.indices.contains(flag + 1) ? arguments[flag + 1] : "voter"
        return AnyView(CabalActionsHarnessScreen(role: role))
    }
}

private struct CabalActionsHarnessScreen: View {
    let role: String
    @State private var model: CabalActionsModel?
    @State private var pot = CabalPotModel.preview(.sampleInvested)
    @State private var path: [AnyAppRoute] = []

    var body: some View {
        NavigationStack(path: $path) {
            VStack(spacing: 0) {
                CabalActionsRow(model: model, retry: { Task { await model?.load() } }) {
                    path.append(AnyAppRoute($0))
                }
                Spacer(minLength: 0)
            }
            .padding(.top, MonacoTheme.Space.gutter)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .monacoCanvas()
            .environment(\.cabalPotModel, pot)
            .navigationTitle("QA pot")
            .navigationDestination(for: AnyAppRoute.self) { $0.destination() }
            .task {
                let created = model ?? CabalActionsModel.preview(Self.sample(role))
                model = created
                await created.load()
                await pot.load()
            }
        }
    }

    private static func sample(_ role: String) -> Components.Schemas.Cabal {
        switch role {
        case "nonvoter": .sample(role: "member", canVote: false)
        case "outsider": .sample(role: nil)
        default: .sample(role: "member", canVote: true)
        }
    }
}
#endif
