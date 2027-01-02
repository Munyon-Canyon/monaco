import MonacoAnalytics
import MonacoCore
import SwiftUI

struct LeaderboardView: View {
    let board: LeaderboardBoardKind
    let range: LeaderboardRange

    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var model: LeaderboardPageModel?
    @State private var lines: ValueChartModel?

    private static let boards: [LeaderboardBoardKind] = [.people, .cabals, .friends]
    private static let skeletonRows = 7

    var body: some View {
        Group {
            if let model, let lines {
                page(model, lines)
            } else {
                Color.clear
            }
        }
        .monacoCanvas()
        .navigationBarTitleDisplayMode(.inline)
        .analyticsScreen("leaderboard")
        .onAppear(perform: prepare)
    }

    private func prepare() {
        guard model == nil else { return }
        let (api, hints) = (environment.api, environment.hints)
        var filters = LeaderboardFilters.standard
        filters.sort = .pnlAmount
        model = LeaderboardPageModel(board: board, range: range, filters: filters) { board, range, filters in
            LeaderboardLoader(
                board: board, range: range, filter: filters.scope.filter, filters: filters, api: api, hints: hints)
        }
        lines = ValueChartModel(
            subjects: [], ranges: LeaderboardRange.boardPeriods, range: range, api: api, hints: hints)
    }

    private func page(_ model: LeaderboardPageModel, _ lines: ValueChartModel) -> some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 0) {
                MonacoPageTitle(text: LeaderboardCopy.title)
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                    .accessibilityIdentifier("leaderboard-large-title")
                controls(model)
                    .padding(.vertical, MonacoTheme.Space.sm)
                content(model, lines)
            }
            .padding(.bottom, MonacoTheme.Space.m)
        }
        .sampleScrollSections()
        .monacoFoldedTitle(LeaderboardCopy.title)
        .refreshable {
            async let rows: Void = model.reload()
            await lines.refresh()
            await rows
        }
        .accessibilityIdentifier("leaderboard-page")
        .safeAreaInset(edge: .bottom, spacing: 0) {
            if let me = model.pinnedMe, !dynamicTypeSize.isAccessibilitySize {
                row(me, line: nil, isLast: true)
                    .accessibilityIdentifier("leaderboard-docked")
                    .padding(.vertical, MonacoTheme.Space.s)
                    .background { MonacoDockBackground().ignoresSafeArea(edges: .bottom) }
            }
        }
        .task(id: model.category) { await model.activate() }
        .task(id: lineSubjects(model)) {
            let wanted = lineSubjects(model)
            if lines.range != wanted.range { await lines.select(wanted.range) }
            await lines.setSubjects(wanted.ids.map { .cabal(id: $0) })
        }
        .task { await lines.observe() }
        .onScreenVisibilityChange {
            model.setVisible($0)
            lines.setVisible($0)
        }
        .onChange(of: model.toast) { _, toast in
            guard let toast else { return }
            toasts.current = MonacoToast(message: toast)
            model.dismissToast()
        }
    }

    private struct LineSubjects: Hashable {
        let range: LeaderboardRange
        let ids: [String]
    }

    private func lineSubjects(_ model: LeaderboardPageModel) -> LineSubjects {
        LineSubjects(range: model.range, ids: model.category == .cabals ? model.entries.map(\.id) : [])
    }

    private func controls(_ model: LeaderboardPageModel) -> some View {
        let layout =
            dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: MonacoTheme.Space.s))
            : AnyLayout(HStackLayout(spacing: 0))
        return layout {
            chips(model)
            period(model)
                .fixedSize()
                .padding(.leading, dynamicTypeSize.isAccessibilitySize ? MonacoTheme.Space.gutter : 0)
                .padding(.trailing, MonacoTheme.Space.gutter)
        }
    }

    private func chips(_ model: LeaderboardPageModel) -> some View {
        MonacoChipBar(
            items: Self.boards, selected: model.category, title: \.label, identifierPrefix: "leaderboard-tab"
        ) { next in
            AppAnalytics.current.step(.leaderboard(.tabSelected), properties: ["tab": .string(next.rawValue)])
            model.select(category: next)
        }
    }

    private func period(_ model: LeaderboardPageModel) -> some View {
        Menu {
            Picker(LeaderboardCopy.periodTitle, selection: periodBinding(model)) {
                ForEach(LeaderboardRange.boardPeriods, id: \.self) { Text($0.boardPeriodName).tag($0) }
            }
            .pickerStyle(.inline)
        } label: {
            HStack(spacing: MonacoTheme.Space.xs) {
                Text(model.range.boardPeriodName)
                Image(monaco: .chevronDown).font(MonacoTheme.Typo.captionStrong)
            }
            .font(MonacoTheme.Typo.subheadStrong)
            .foregroundStyle(MonacoTheme.primaryText)
            .lineLimit(1)
            .padding(.horizontal, MonacoTheme.Space.sm)
            .frame(minHeight: MonacoButtonMetrics.hitTarget)
            .monacoMaterial(.glass, in: .monacoPill)
            .contentShape(Capsule())
        }
        .accessibilityLabel("\(LeaderboardCopy.periodTitle), \(model.range.boardPeriodName)")
        .accessibilityIdentifier("leaderboard-period")
    }

    private func periodBinding(_ model: LeaderboardPageModel) -> Binding<LeaderboardRange> {
        Binding(
            get: { model.range },
            set: { next in
                AppAnalytics.current.step(
                    .leaderboard(.periodSelected), properties: ["period": .string(next.rawValue)])
                model.select(range: next)
            })
    }

    @ViewBuilder private func content(_ model: LeaderboardPageModel, _ lines: ValueChartModel) -> some View {
        switch model.pageState {
        case .loading:
            ForEach(0..<Self.skeletonRows, id: \.self) { _ in RankedRowSkeleton() }
                .accessibilityElement(children: .ignore)
                .accessibilityLabel("Loading the leaderboard")
                .accessibilityIdentifier("leaderboard-loading")
        case .failed:
            EmptyState(
                title: LeaderboardCopy.errorTitle, message: LeaderboardCopy.errorMessage,
                actionTitle: LeaderboardCopy.tryAgain, actionIdentifier: "leaderboard-error",
                systemImage: MonacoIcon.offline.symbol
            ) { model.retry() }
        case .empty, .filteredEmpty:
            EmptyState(
                title: model.category == .friends ? LeaderboardCopy.followingEmptyTitle : LeaderboardCopy.emptyTitle,
                message: model.category == .friends
                    ? LeaderboardCopy.followingEmptyMessage : LeaderboardCopy.emptyMessage,
                systemImage: MonacoIcon.markets.symbol
            )
            .accessibilityIdentifier("leaderboard-empty")
        case .rows, .stale:
            let rows = model.entries
            ForEach(rows) { entry in
                NavigationLink(value: route(entry.row, in: model.category)) {
                    row(entry.row, line: line(entry.id, lines, range: model.range), isLast: entry.id == rows.last?.id)
                }
                .buttonStyle(.monacoRow)
                .accessibilityIdentifier("leaderboard-row-\(entry.id)")
                .onAppear {
                    guard entry.id == rows.last?.id, model.hasMore else { return }
                    Task { await model.loadMore() }
                }
            }
        }
    }

    private func line(_ id: String, _ lines: ValueChartModel, range: LeaderboardRange) -> [CurvePoint]? {
        guard lines.shownRange == range else { return nil }
        return lines.curves?[.cabal(id: id)]?.plotted(.pnl)
    }

    private func route(_ row: LeaderboardRowView, in board: LeaderboardBoardKind) -> AnyAppRoute {
        board == .cabals ? AnyAppRoute(CabalRoute(id: row.id)) : AnyAppRoute(UserProfileRoute(userID: row.id))
    }

    private func row(_ row: LeaderboardRowView, line: [CurvePoint]?, isLast: Bool) -> some View {
        RankedRow(
            rank: row.rank, name: row.name, isYou: row.isViewer,
            pnl: CabalsTabCopy.shortDollars(signedMicros: row.pnlMicros),
            percent: row.returnBps.map { PercentFormatter.format(basisPoints: $0, signed: true, fractionDigits: 1) }
                ?? "—",
            direction: PortfolioSummary.Direction(pnlMicros: row.pnlMicros), line: line, isLast: isLast
        ) {
            if model?.category == .cabals {
                CabalMark(
                    groupId: row.id, name: row.name, size: RankedRowMetrics.faceSize, pictureUrl: row.pictureURL)
            } else {
                MonacoAvatar(
                    photoURL: row.pictureURL, displayName: row.name, size: RankedRowMetrics.faceSize, seed: row.id)
            }
        }
    }
}
