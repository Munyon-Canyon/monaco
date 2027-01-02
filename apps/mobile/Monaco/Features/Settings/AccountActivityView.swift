import MonacoCore
import SwiftUI

struct AccountActivityView: View {
    @Environment(AppEnvironment.self) private var environment
    @State private var model: AccountActivityModel?

    var body: some View {
        AccountActivityList(model: model)
            .task {
                let model = preparedModel()
                await model.load()
                await model.observe()
            }
    }

    private func preparedModel() -> AccountActivityModel {
        if let model { return model }
        let created = AccountActivityModel(api: environment.api, hints: environment.hints, clock: Date.init)
        model = created
        return created
    }
}

struct AccountActivityList: View {
    let model: AccountActivityModel?

    @Environment(ToastCenter.self) private var toasts

    var body: some View {
        ScrollView {
            content
        }
        .refreshable { await model?.refresh() }
        .monacoCanvas()
        .monacoTopLevelHeader(title: "History")
        .onChange(of: model?.toast) { _, message in
            guard let model, let message else { return }
            toasts.current = MonacoToast(message: message)
            model.dismissToast()
        }
        .onChange(of: model?.rows.count) { _, _ in
            Task { await model?.fillFilter() }
        }
        .onScreenVisibilityChange { model?.setVisible($0) }
    }

    @ViewBuilder private var content: some View {
        switch model?.phase ?? .loading {
        case .loading:
            skeleton
        case .failed:
            MoneyLoadFailure(identifier: "account-activity-error") {
                Task { await model?.load() }
            }
        case .empty:
            VStack(alignment: .leading, spacing: 0) {
                header
                EmptyState(
                    title: "No transactions yet",
                    message: "Deposits, redemptions and withdrawals will appear here.",
                    systemImage: MonacoIcon.receipt.symbol
                )
                .accessibilityIdentifier("account-activity-empty")
            }
        case .loaded:
            VStack(alignment: .leading, spacing: 0) {
                header
                list
            }
            .padding(.bottom, MonacoTheme.Space.l)
        }
    }

    private var skeleton: some View {
        VStack(alignment: .leading, spacing: 0) {
            header
                .disabled(true)
            MonacoRowSkeleton(rows: 6, markShape: .circle)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Loading activity")
    }

    private var header: some View {
        MonacoChipBar(
            items: AccountActivityModel.Filter.allCases, selected: model?.filter ?? .all, title: Self.title,
            identifierPrefix: "account-activity-filter"
        ) { selected in
            model?.filter = selected
            Task { await model?.fillFilter() }
        }
        .padding(.vertical, MonacoTheme.Space.s)
    }

    static func title(_ filter: AccountActivityModel.Filter) -> String {
        switch filter {
        case .all: "All"
        case .incoming: "In"
        case .outgoing: "Out"
        case .pending: "Pending"
        }
    }

    private var filterEmptyTitle: String {
        switch model?.filter ?? .all {
        case .all: "No transactions yet"
        case .incoming: "No money in yet"
        case .outgoing: "No money out yet"
        case .pending: "No pending transfers"
        }
    }

    @ViewBuilder private var list: some View {
        let rows = model?.visibleRows ?? []
        if model?.isFilterEmpty == true {
            EmptyState(
                title: filterEmptyTitle,
                systemImage: MonacoIcon.receipt.symbol
            )
            .accessibilityIdentifier("account-activity-filter-empty")
        } else {
            MonacoGroupedList {
                LazyVStack(spacing: 0) {
                    ForEach(rows) { row in
                        NavigationLink(
                            value: AnyAppRoute(AccountTxnReceiptRoute(row: row))
                        ) {
                            AccountActivityRowView(row: row, isLast: row.id == rows.last?.id)
                        }
                        .buttonStyle(.monacoRow)
                        .accessibilityIdentifier("account-activity-row-\(row.id)")
                        .onAppear {
                            guard row.id == rows.last?.id else { return }
                            Task { await model?.loadMore() }
                        }
                    }
                }
                if model?.isLoadingMore == true {
                    MonacoRowSkeleton(rows: 1, markShape: .circle)
                }
            }
        }
    }
}

struct AccountActivityRowView: View {
    let row: AccountActivityRow
    let isLast: Bool

    private static let dateWidth: CGFloat = 32
    private static let markSize: CGFloat = 44

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @ScaledMetric(relativeTo: .title3) private var dateColumn = Self.dateWidth

    private var layout: MonacoRowLayout { MonacoRowLayout(dynamicTypeSize: dynamicTypeSize) }

    var body: some View {
        Group {
            if layout.isStacked {
                VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
                    HStack(spacing: MonacoTheme.Space.sm) {
                        date
                        mark
                    }
                    labels
                    amount
                }
            } else {
                HStack(spacing: MonacoTheme.Space.sm) {
                    date
                    mark
                    labels
                    amount
                        .layoutPriority(1)
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.vertical, MonacoTheme.Space.sm)
        .overlay(alignment: .bottom) {
            if !isLast { MonacoRule() }
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .contentShape(Rectangle())
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Self.spokenLabel(for: row))
    }

    private var date: some View {
        VStack(spacing: 0) {
            Text(row.month)
                .font(MonacoTheme.Typo.subhead)
                .foregroundStyle(MonacoTheme.secondaryText)
            Text(row.day)
                .font(MonacoTheme.Typo.section)
                .foregroundStyle(MonacoTheme.primaryText)
        }
        .lineLimit(1)
        .fixedSize()
        .frame(minWidth: dateColumn)
    }

    @ViewBuilder private var mark: some View {
        if let cabal = row.cabal {
            CabalMark(groupId: cabal.id, name: cabal.name, size: Self.markSize, pictureUrl: nil)
        } else {
            SunkenGlyphMark(systemImage: row.glyph, size: Self.markSize)
        }
    }

    private var labels: some View {
        MonacoRowLabels(
            title: row.title, titleFont: MonacoTheme.Typo.headline, subtitle: row.subtitle,
            subtitleColor: row.status == .failed ? MonacoTheme.loss : MonacoTheme.secondaryText, layout: layout
        ) {}
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var amount: some View {
        Text(row.listAmount)
            .moneyFigure(.row)
            .foregroundStyle(row.status == .failed ? MonacoTheme.secondaryText : MonacoTheme.ink)
            .lineLimit(1)
            .minimumScaleFactor(MoneyStyle.row.minimumScaleFactor)
    }

    static func spokenLabel(for row: AccountActivityRow) -> String {
        [row.title, row.subtitle, row.listAmount, row.fullDate].joined(separator: ", ")
    }
}

#if DEBUG
final class AccountActivitySampleHarnessEntry: SampleHarnessEntry {
    @MainActor
    override class func root(arguments: [String], auth _: PrivyAuthService) -> AnyView? {
        guard let flag = arguments.firstIndex(of: "-accountActivityHarness") else { return nil }
        let mode = arguments.indices.contains(flag + 1) ? arguments[flag + 1] : "full"
        return AnyView(AccountActivityHarnessScreen(mode: mode))
    }
}

private struct AccountActivityHarnessScreen: View {
    let mode: String

    @Environment(AppEnvironment.self) private var environment
    @State private var model: AccountActivityModel?
    @State private var path: [AnyAppRoute] = []

    var body: some View {
        NavigationStack(path: $path) {
            AccountActivityList(model: model)
                .navigationDestination(for: AnyAppRoute.self) { $0.destination() }
                .task {
                    let created = await makeModel()
                    model = created
                    if mode == "pending" { created.filter = .pending }
                    await created.load()
                    await created.fillFilter()
                    await created.observe()
                }
        }
    }

    private func makeModel() async -> AccountActivityModel {
        switch mode {
        case "live":
            if !environment.isSignedIn, let session = DevSession.fromLaunchEnvironment() {
                await environment.signIn(dev: session)
            }
            return AccountActivityModel(api: environment.api, hints: environment.hints, clock: Date.init)
        case "ready": return .preview(.ready, clock: Date.init)
        case "pending": return .preview(.pending, clock: Date.init)
        case "empty": return .preview(.empty, clock: Date.init)
        case "loading": return .preview(.loading, clock: Date.init)
        case "error": return .preview(.error, clock: Date.init)
        default: return .preview(.full, clock: Date.init)
        }
    }
}
#endif
