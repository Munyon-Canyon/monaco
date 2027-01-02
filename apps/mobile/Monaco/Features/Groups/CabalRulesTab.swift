import MonacoAPI
import MonacoCore
import SwiftUI

enum CabalRulesSlot: CabalSection {
    static let isLive = true

    static func body(for _: CabalContext) -> some View {
        CabalRulesTab()
    }
}

enum CabalRulesTabCopy {
    static let loading = "Loading the rules"
    static let failedThing = "the rules"
    static let readOnlyHint = "Voters propose rule changes."
    static let proposedAction = "View"
}

struct CabalRulesTab: View {
    @Environment(\.cabalModel) private var cabalModel

    var body: some View {
        Group {
            switch cabalModel?.state ?? .loading {
            case .idle, .loading:
                SkeletonBlock(height: CabalRulesTabMetrics.skeletonHeight, radius: MonacoTheme.Radius.card)
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                    .accessibilityElement()
                    .accessibilityLabel(CabalRulesTabCopy.loading)
                    .accessibilityIdentifier("cabal-rules-loading")
            case .failed:
                MonacoErrorRow(thing: CabalRulesTabCopy.failedThing, identifier: "cabal-rules-failed", inset: false) {
                    Task { await cabalModel?.load() }
                }
            case .loaded(let cabal):
                CabalRulesBody(cabal: cabal)
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("cabal-rules")
    }
}

enum CabalRulesSidesGate {
    static func shouldOpen(requested: Bool, current: Bool, isOpen: Bool) -> Bool {
        requested != current && !isOpen
    }
}

enum CabalRulesTabMetrics {
    static let skeletonHeight: CGFloat = 196
}

private struct CabalRulesBody: View {
    let cabal: Components.Schemas.Cabal

    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @Environment(\.hostMainTab) private var hostMainTab
    @Environment(\.cabalModel) private var cabalModel
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var proposal: CabalRuleProposalModel?

    private var canPropose: Bool { cabal.me?.canPropose == true }

    var body: some View {
        let rows = CabalRulesRows(cabal)
        VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
            MonacoCard(style: .inset) {
                VStack(spacing: 0) {
                    ForEach(Array(rows.rows.enumerated()), id: \.element.id) { index, row in
                        ruleRow(row, isLast: index == rows.rows.count - 1, showSides: rows.showSides)
                    }
                }
            }
            .padding(.horizontal, MonacoTheme.Space.gutter)
            Text(rows.footer)
                .font(MonacoTheme.Typo.caption)
                .foregroundStyle(MonacoTheme.muted)
                .fixedSize(horizontal: false, vertical: true)
                .padding(.horizontal, MonacoTheme.Space.gutter)
                .accessibilityIdentifier("cabal-rules-footer")
        }
        .task {
            #if DEBUG
            if ProcessInfo.processInfo.arguments.contains("-MonacoSampleRuleSheet") {
                proposal = CabalRuleProposalModel(cabal: cabal, change: .showSides(true), api: environment.api)
            }
            #endif
        }
        .sheet(item: $proposal) { model in
            CabalRuleProposalSheet(model: model) { outcome in
                proposal = nil
                handle(outcome)
            }
        }
    }

    @ViewBuilder
    private func ruleRow(_ row: CabalRulesRows.Row, isLast: Bool, showSides: Bool) -> some View {
        if row.kind == .showSides {
            let binding = sidesBinding(current: showSides)
            CabalRulesRow(title: row.title, isLast: isLast) {
                Toggle(row.title, isOn: binding)
                    .labelsHidden()
                    .frame(minHeight: MonacoButtonMetrics.hitTarget)
                    .disabled(!canPropose)
            }
            .contentShape(Rectangle())
            .onTapGesture {
                guard canPropose else { return }
                Haptics.selection()
                binding.wrappedValue.toggle()
            }
            .accessibilityRepresentation {
                Toggle(row.title, isOn: binding)
                    .disabled(!canPropose)
                    .accessibilityHint(canPropose ? "" : CabalRulesTabCopy.readOnlyHint)
                    .accessibilityIdentifier("cabal-rules-show-sides-toggle")
            }
        } else {
            CabalRulesRow(title: row.title, isLast: isLast) {
                Text(row.value)
                    .font(MonacoTheme.Typo.body)
                    .foregroundStyle(MonacoTheme.secondaryText)
                    .fixedSize(horizontal: false, vertical: true)
                    .multilineTextAlignment(dynamicTypeSize.isAccessibilitySize ? .leading : .trailing)
            }
            .accessibilityElement(children: .combine)
            .accessibilityIdentifier("cabal-rules-\(row.kind.rawValue)")
        }
    }

    private func sidesBinding(current: Bool) -> Binding<Bool> {
        Binding(
            get: { current },
            set: { requested in
                guard CabalRulesSidesGate.shouldOpen(requested: requested, current: current, isOpen: proposal != nil)
                else { return }
                proposal = CabalRuleProposalModel(
                    cabal: cabal, change: .showSides(requested), api: environment.api)
            }
        )
    }

    private func handle(_ outcome: CabalRuleProposalModel.Outcome) {
        switch outcome {
        case .proposed(let proposalID):
            toasts.current = MonacoToast(
                message: outcome.toast, isSuccess: true,
                action: MonacoToastAction(title: CabalRulesTabCopy.proposedAction) { open(proposalID) })
        case .alreadyOpen, .refused, .failed:
            toasts.current = MonacoToast(message: outcome.toast)
        }
        Task { await cabalModel?.load() }
    }

    private func open(_ proposalID: String) {
        environment.navigator.open(
            ProposalRoute(proposalID: proposalID), in: hostMainTab ?? environment.navigator.selectedTab)
    }
}

private struct CabalRulesRow<Value: View>: View {
    let title: String
    let isLast: Bool
    @ViewBuilder let value: () -> Value

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        let layout =
            dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: MonacoTheme.Space.xs))
            : AnyLayout(HStackLayout(spacing: MonacoTheme.Space.s))
        layout {
            Text(title)
                .font(MonacoTheme.Typo.body)
                .foregroundStyle(MonacoTheme.primaryText)
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
            value()
        }
        .padding(.leading, CabalCardRowMetrics.leadingInset)
        .padding(.vertical, MonacoTheme.Space.s)
        .frame(minHeight: CabalCardRowMetrics.minHeight)
        .contentShape(Rectangle())
        .overlay(alignment: .bottom) {
            if !isLast {
                MonacoRule().padding(.leading, CabalCardRowMetrics.leadingInset)
            }
        }
    }
}

enum CabalCardRowMetrics {
    static let minHeight: CGFloat = 52
    static let iconWidth: CGFloat = 24
    static let leadingInset: CGFloat = MonacoTheme.Space.xs
}

struct CabalCardRow<Trailing: View>: View {
    let symbol: String
    var tone: Color = MonacoTheme.primaryText
    let title: String
    var titleTone: Color = MonacoTheme.primaryText
    let detail: String?
    let isLast: Bool
    @ViewBuilder let trailing: () -> Trailing
    @ScaledMetric(relativeTo: .title3) private var iconWidth: CGFloat = CabalCardRowMetrics.iconWidth
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var stacks: Bool { dynamicTypeSize.isAccessibilitySize }

    var body: some View {
        let layout =
            stacks
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: MonacoTheme.Space.xs))
            : AnyLayout(HStackLayout(spacing: MonacoTheme.Space.m))
        HStack(spacing: MonacoTheme.Space.m) {
            layout {
                Image(systemName: symbol)
                    .font(.title3)
                    .foregroundStyle(tone)
                    .frame(width: iconWidth, alignment: stacks ? .leading : .center)
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
                    Text(title)
                        .font(MonacoTheme.Typo.rowTitle)
                        .foregroundStyle(titleTone)
                        .fixedSize(horizontal: false, vertical: true)
                    if let detail {
                        Text(detail)
                            .font(MonacoTheme.Typo.subhead)
                            .foregroundStyle(MonacoTheme.secondaryText)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
                .layoutPriority(1)
            }
            .layoutPriority(1)
            Spacer(minLength: MonacoTheme.Space.s)
            trailing()
        }
        .padding(.leading, CabalCardRowMetrics.leadingInset)
        .padding(.vertical, MonacoTheme.Space.s)
        .frame(minHeight: CabalCardRowMetrics.minHeight)
        .contentShape(Rectangle())
        .overlay(alignment: .bottom) {
            if !isLast {
                MonacoRule().padding(
                    .leading,
                    stacks
                        ? CabalCardRowMetrics.leadingInset
                        : CabalCardRowMetrics.leadingInset + iconWidth + MonacoTheme.Space.m)
            }
        }
    }
}

enum CabalRulesFactsSlot: CabalSection {
    static let isLive = true

    static func body(for context: CabalContext) -> some View {
        CabalRulesFacts(cabalID: context.cabalID)
    }
}

struct CabalRulesFacts: View {
    let cabalID: String

    @Environment(AppEnvironment.self) private var environment
    @Environment(\.hostMainTab) private var hostMainTab
    @Environment(\.cabalModel) private var cabalModel

    var body: some View {
        if let cabal = cabalModel?.cabal {
            let facts = CabalRulesRows.facts(cabal)
            VStack(alignment: .leading, spacing: 0) {
                MonacoSectionHeader("Rules", trailing: "Edit", actionIdentifier: "cabal-rules-edit") {
                    environment.navigator.open(
                        CabalRulesRoute(cabalID: cabalID), in: hostMainTab ?? environment.navigator.selectedTab)
                }
                .linkAction()
                MonacoCard(style: .inset) {
                    MonacoKeyRows {
                        ForEach(facts) { fact in
                            ReceiptLine(
                                label: fact.title, value: .words(fact.value), isLast: fact.id == facts.last?.id)
                        }
                    }
                }
            }
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("cabal-rules-facts")
        }
    }
}

nonisolated struct CabalRulesRoute: AppRoute {
    let cabalID: String

    @MainActor func destination() -> some View {
        CabalRulesPage(cabalID: cabalID)
    }
}

struct CabalRulesPage: View {
    let cabalID: String

    @Environment(AppEnvironment.self) private var environment
    @State private var models = CabalScreenModels()

    var body: some View {
        let (cabal, _) = models.prepared(cabalID: cabalID, environment: environment)
        ScrollView {
            CabalRulesTab()
                .padding(.vertical, MonacoTheme.Space.m)
        }
        .environment(\.cabalModel, cabal)
        .monacoCanvas()
        .navigationTitle("Rules")
        .navigationBarTitleDisplayMode(.inline)
        .monacoTabBarHidden()
        .task {
            await cabal.load()
            await cabal.observe()
        }
        .onScreenVisibilityChange { cabal.setVisible($0) }
    }
}
