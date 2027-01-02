import MonacoAPI
import MonacoCore
import SwiftUI

struct FeedView: View {
    @Environment(AppEnvironment.self) private var environment
    @State private var model: FeedModel?
    @State private var people: FeedPeopleModel?
    private let makeModel: @MainActor (AppEnvironment) -> FeedModel
    private let makePeople: @MainActor (AppEnvironment) -> FeedPeopleModel
    private let isOffline: Bool

    init(
        makeModel: @escaping @MainActor (AppEnvironment) -> FeedModel = FeedView.liveModel,
        makePeople: @escaping @MainActor (AppEnvironment) -> FeedPeopleModel = { FeedPeopleModel(api: $0.api) },
        isOffline: Bool = false
    ) {
        self.makeModel = makeModel
        self.makePeople = makePeople
        self.isOffline = isOffline
    }

    var body: some View {
        ZStack {
            MonacoTheme.canvas.ignoresSafeArea()
            if let model, let people {
                FeedScreen(model: model, people: people, network: NetworkPathModel(forcedOffline: isOffline))
            } else {
                FeedSkeleton()
                    .frame(maxHeight: .infinity, alignment: .top)
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("feed-root")
        .task { await start() }
        .onScreenVisibilityChange { model?.setVisible($0) }
    }

    private func start() async {
        let model = preparedModel()
        await model.load()
        await model.observe()
    }

    private func preparedModel() -> FeedModel {
        if let model { return model }
        let created = makeModel(environment)
        people = makePeople(environment)
        model = created
        return created
    }

    static func liveModel(_ environment: AppEnvironment) -> FeedModel {
        FeedModel(
            api: environment.api,
            viewerID: environment.viewer?.userID,
            hints: environment.hints,
            clock: ContinuousClock()
        )
    }
}

struct FeedSkeleton: View {
    var body: some View {
        VStack(spacing: 0) {
            ForEach(0..<FeedScreenMetrics.skeletonRows, id: \.self) { _ in FeedSkeletonRow() }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Loading the feed")
        .accessibilityIdentifier("feed-loading")
    }
}

private struct FeedSkeletonRow: View {
    var body: some View {
        HStack(alignment: .top, spacing: FeedPostMetrics.gap) {
            SkeletonBlock(
                width: FeedPostMetrics.lead, height: FeedPostMetrics.lead, radius: FeedPostMetrics.lead / 2)
            VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
                SkeletonFraction(0.5) { SkeletonBar() }
                SkeletonFraction(0.8) { SkeletonBar() }
                SkeletonBlock(height: FeedScreenMetrics.boxHeight, radius: MonacoTheme.Radius.box)
            }
        }
        .modifier(FeedRowFrame())
    }
}

private struct FeedRowFrame: ViewModifier {
    func body(content: Content) -> some View {
        content
            .padding(.top, FeedScreenMetrics.rowTop)
            .padding(.bottom, FeedScreenMetrics.rowBottom)
            .overlay(alignment: .bottom) { MonacoRule(color: MonacoTheme.hairline) }
            .padding(.horizontal, MonacoTheme.Space.gutter)
    }
}

private struct FeedPeek: Identifiable {
    let item: Components.Schemas.FeedItem
    let frame: CGRect

    var id: String { item.id }
}

private struct FeedReply: Identifiable {
    let item: Components.Schemas.FeedItem
    let comments: CommentsModel

    var id: String { item.id }
}

private struct FeedScreen: View {
    let model: FeedModel
    let people: FeedPeopleModel
    @State var network: NetworkPathModel

    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @State private var readingID: Components.Schemas.FeedItem.ID?
    @State private var showsMuted = false
    @State private var reporting: ReportTarget?
    @State private var blocking: BlockTarget?
    @State private var replying: FeedReply?
    @State private var peeking: FeedPeek?
    @State private var picking: Components.Schemas.FeedItem?
    @State private var muting: Components.Schemas.FeedItem?
    @State private var isSharing = false
    @State private var afterPeek: (() -> Void)?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                if !showsOnlyPeople { filter }
                if !network.isOnline, !model.items.isEmpty { offlineRow }
                content
            }
            .padding(.bottom, MonacoTheme.Space.m)
        }
        .scrollPosition(id: $readingID, anchor: .top)
        .refreshable {
            async let suggestions: Void? = model.isQuietWeek || model.phase == .followsNobody ? people.refresh() : nil
            await model.refresh()
            _ = await suggestions
        }
        .monacoCanvas()
        .environment(\.canvasHasOrbs, false)
        .navigationDestination(isPresented: $showsMuted) { FeedMutesView() }
        .reportSheet($reporting)
        .blockConfirmation($blocking)
        .sheet(item: $replying) { reply in
            ReplySheet(model: reply.comments, target: .post(reply.item))
                .onChange(of: reply.comments.lastPostedID) { _, id in
                    if id != nil { replying = nil }
                }
        }
        .sheet(item: $picking) { item in
            EmojiPickerSheet(onPick: { emoji in Task { await model.react(emoji, on: item) } })
        }
        .fullScreenCover(item: $peeking, onDismiss: runAfterPeek) { peek in
            overlay(peek).presentationBackground(.clear)
        }
        .confirmationDialog(
            "Hide or mute", isPresented: Binding(get: { muting != nil }, set: { if !$0 { muting = nil } }),
            presenting: muting
        ) { item in
            ForEach(model.muteOptions(for: item)) { option in
                Button(option.menuTitle) { mute(option) }
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: .monacoBlocksChanged)) { _ in
            Task { await model.refresh() }
        }
        .onAppear { network.start() }
        .onDisappear { network.stop() }
        .onChange(of: network.isOnline) { _, isOnline in
            if isOnline { Task { await model.load() } }
        }
        .onChange(of: model.failureTick) { _, _ in
            guard let error = model.lastError else { return }
            toasts.show(error)
        }
    }

    private var offlineRow: some View {
        MonacoOfflineRow(loadedAt: model.loadedAt) {
            guard network.isOnline else {
                toasts.current = MonacoToast(message: OfflineCopy.stillOffline)
                return
            }
            Task { await model.load() }
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .padding(.vertical, MonacoTheme.Space.s)
    }

    private var showsOnlyPeople: Bool { model.isQuietWeek && model.items.isEmpty }

    private var filter: some View {
        HStack(spacing: 0) {
            MonacoChipBar(
                items: FeedScope.chips, selected: model.query.scope, title: \.title, identifierPrefix: "feed-scope",
                select: select)
            filterMenu
                .padding(.trailing, MonacoTheme.Space.s)
        }
    }

    private var filterMenu: some View {
        Menu {
            Picker("From", selection: Binding(get: { model.query.scope }, set: select)) {
                ForEach(FeedScope.menu, id: \.self) { scope in
                    Text(scope.title).tag(scope).accessibilityIdentifier("feed-scope-\(scope.title)")
                }
            }
            .pickerStyle(.inline)
            Button("Muted") { showsMuted = true }
                .accessibilityIdentifier("feed-muted-link")
        } label: {
            HStack(spacing: MonacoTheme.Space.xs) {
                if FeedScope.menu.contains(model.query.scope) { Text(model.query.scope.title) }
                Image(monaco: .filter)
            }
            .font(MonacoTheme.Typo.subheadStrong)
            .foregroundStyle(MonacoTheme.secondaryText)
            .fixedSize()
            .frame(minWidth: MonacoButtonMetrics.hitTarget, minHeight: MonacoButtonMetrics.hitTarget)
            .contentShape(Rectangle())
        }
        .accessibilityLabel("Filter feed")
        .accessibilityValue(model.query.scope.title)
        .accessibilityIdentifier("feed-filter")
    }

    private func select(_ scope: FeedScope) {
        readingID = nil
        Task { await model.select(scope) }
    }

    private var isFiltered: Bool {
        model.query.scope != .network
    }

    private func mute(_ option: FeedMuteOption) {
        Task {
            guard let receipt = await model.mute(option) else { return }
            toasts.show(
                success: receipt.message,
                action: MonacoToastAction(title: "Undo") { Task { await model.undo(receipt) } })
        }
    }

    @ViewBuilder private var content: some View {
        if model.isQuietWeek {
            quietWeek
        } else {
            ZStack(alignment: .top) { phased }.animation(
                .easeOut(duration: MonacoTheme.Motion.press), value: model.phase)
        }
    }

    @ViewBuilder private var phased: some View {
        switch model.phase {
        case .loading:
            FeedSkeleton()
        case .empty:
            EmptyState(
                title: "Nothing here yet", message: "Change the filter to see more.",
                systemImage: MonacoIcon.filter.symbol
            )
            .accessibilityIdentifier("feed-empty")
        case .followsNobody:
            FeedPeople(model: people)
        case .failed:
            EmptyState(
                title: "Couldn’t load this view",
                message: "Your existing information hasn’t been changed. Try again when your connection is available.",
                actionTitle: "Try again", actionIdentifier: "feed-error", systemImage: MonacoIcon.offline.symbol,
                action: { Task { await model.reload() } }
            )
        case .loaded:
            timeline
        }
    }

    private var quietWeek: some View {
        VStack(alignment: .leading, spacing: 0) {
            FeedPeople(model: people)
                .overlay(alignment: .topTrailing) {
                    if showsOnlyPeople { filterMenu.padding(.trailing, MonacoTheme.Space.s) }
                }
            if !model.fromEveryone.isEmpty {
                MonacoSectionHeader(
                    "From everyone", trailing: "See all", actionIdentifier: "feed-see-all",
                    action: { select(.everyone) }
                )
                .padding(.horizontal, MonacoTheme.Space.gutter)
                .padding(.top, MonacoTheme.Space.m)
                LazyVStack(spacing: 0) {
                    ForEach(model.fromEveryone) { row($0, now: Date()) }
                }
            }
            if !model.items.isEmpty {
                MonacoSectionHeader("Earlier")
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                    .padding(.top, MonacoTheme.Space.m)
                    .accessibilityIdentifier("feed-earlier")
                timeline
            }
        }
    }

    private var timeline: some View {
        let items = model.items
        let now = Date()
        return VStack(spacing: 0) {
            LazyVStack(spacing: 0) {
                ForEach(Array(items.enumerated()), id: \.element.id) { index, item in
                    row(item, now: now)
                        .onAppear {
                            guard index >= items.count - 5, !model.loadMoreFailed else { return }
                            Task { await model.loadMore() }
                        }
                }
            }
            .scrollTargetLayout()
            footer
                .padding(.horizontal, MonacoTheme.Space.gutter)
        }
    }

    private func row(_ item: Components.Schemas.FeedItem, now: Date) -> some View {
        FeedPost(item: item, now: now, actions: menu(for: item) + [pickReaction(for: item)]) {
            PostReactionsSlot(item: item, model: model) { reply(to: item) }
                .padding(.top, MonacoTheme.Space.xs)
        }
        .modifier(FeedRowFrame())
        .peekOnHold { frame in
            withoutAnimation { peeking = FeedPeek(item: item, frame: frame) }
        }
    }

    private func pickReaction(for item: Components.Schemas.FeedItem) -> PeekAction {
        PeekAction(id: "feed-action-react", title: "React", icon: .heart) { picking = item }
    }

    @ViewBuilder private var footer: some View {
        if model.isLoadingMore {
            FeedSkeletonRow()
        } else if model.loadMoreFailed {
            VStack(spacing: MonacoTheme.Space.sm) {
                MonacoNotice(.warn, message: "Older updates couldn’t load. The items above are still here.")
                Button("Retry older updates") { Task { await model.loadMore() } }
                    .buttonStyle(.monacoOutline)
                    .accessibilityIdentifier("feed-load-more-retry")
            }
        } else if model.pager.phase == .exhausted {
            Text(isFiltered ? "No more matching updates" : "You’re caught up")
                .font(MonacoTheme.Typo.caption)
                .foregroundStyle(MonacoTheme.secondaryText)
                .frame(maxWidth: .infinity, minHeight: FeedScreenMetrics.footerHeight)
                .accessibilityIdentifier("feed-caught-up")
        }
    }
}

extension FeedScreen {
    private func reply(to item: Components.Schemas.FeedItem) {
        switch ReplyControlAction.action(for: item) {
        case .openProposal(let proposalID, let focus):
            environment.navigator.open(ProposalRoute(proposalID: proposalID, focus: focus), in: .home)
        case .presentSheet:
            let comments = CommentsModel.forPost(
                item: item, api: environment.api, hints: environment.hints, clock: ContinuousClock(),
                onPosted: { [model] in model.didReply(to: item.id) })
            comments.presentReplySheet(.post(item))
            replying = FeedReply(item: item, comments: comments)
        case .openPost(let itemID):
            environment.navigator.open(FeedItemRoute(itemID: itemID), in: .home)
        }
    }

    private func share(_ item: Components.Schemas.FeedItem) {
        guard !isSharing else { return }
        isSharing = true
        Task {
            defer { isSharing = false }
            let links = InviteLinkModel(api: environment.api, hints: environment.hints)
            await links.load()
            SystemShare.present(FeedShareContent.payload(for: item, links: links.links))
        }
    }

    private func menu(for item: Components.Schemas.FeedItem) -> [PeekAction] {
        let isLiked = model.reactions(for: item).contains { $0.emoji == QuickReactions.like && $0.mine }
        var actions: [PeekAction] = [
            PeekAction(id: "feed-action-like", title: isLiked ? "Unlike" : "Like", icon: .heart, isOn: isLiked) {
                Task { await model.react(QuickReactions.like, on: item) }
            },
            PeekAction(id: "feed-action-reply", title: "Reply", icon: .reply) { reply(to: item) },
            PeekAction(id: "feed-action-share", title: "Share", icon: .share) { share(item) },
            PeekAction(id: "feed-action-mute", title: "Hide or mute", icon: .hide) { muting = item },
        ]
        if let report = model.reportTarget(for: item) {
            actions.append(
                PeekAction(id: "feed-action-report", title: "Report", icon: .report, isDestructive: true) {
                    reporting = ReportTarget(kind: report.kind, targetID: report.targetID)
                })
        }
        if let person = model.blockTarget(for: item) {
            actions.append(
                PeekAction(id: "feed-action-block", title: "Block \(person.name)", icon: .block, isDestructive: true) {
                    blocking = BlockTarget(userID: person.userID, name: person.name)
                })
        }
        return actions
    }

    private func overlay(_ peek: FeedPeek) -> some View {
        let item = peek.item
        return PeekOverlay(
            target: .feedItem(item.id), frame: peek.frame, identifier: "feed-actions-\(item.id)",
            actions: menu(for: item).map { action in
                PeekAction(
                    id: action.id, title: action.title, icon: action.icon, isOn: action.isOn,
                    isDestructive: action.isDestructive
                ) { afterPeek = action.perform }
            },
            onReact: { emoji in afterPeek = { Task { await model.react(emoji, on: item) } } },
            onOpenPicker: { afterPeek = { picking = item } },
            onDismiss: { withoutAnimation { peeking = nil } },
            lifted: {
                FeedPost(item: item, now: Date(), isLifted: true, opensPost: false) { EmptyView() }
                    .padding(.horizontal, FeedScreenMetrics.rowTop)
                    .padding(.vertical, MonacoTheme.Space.m)
            }
        )
    }

    private func runAfterPeek() {
        let work = afterPeek
        afterPeek = nil
        work?()
    }
}

enum FeedScreenMetrics {
    static let footerHeight: CGFloat = 48
    static let boxHeight: CGFloat = 66
    static let rowTop: CGFloat = 14
    static let rowBottom: CGFloat = 18
    static let skeletonRows = 4
}

#if DEBUG
final class FeedSampleHarnessEntry: SampleHarnessEntry {
    @MainActor
    override class func root(arguments: [String], auth _: PrivyAuthService) -> AnyView? {
        guard let flag = arguments.firstIndex(of: "-feedHarness") else { return nil }
        let raw = arguments.indices.contains(flag + 1) ? arguments[flag + 1] : "items"
        return AnyView(FeedHarnessScreen(mode: FeedModel.PreviewMode(rawValue: raw) ?? .items))
    }
}

private struct FeedHarnessScreen: View {
    let mode: FeedModel.PreviewMode

    @State private var path: [AnyAppRoute] = []

    var body: some View {
        FeedSampleTabFrame {
            NavigationStack(path: $path) {
                FeedView(
                    makeModel: { _ in .preview(mode, clock: ContinuousClock()) }, makePeople: { _ in .preview() },
                    isOffline: mode == .offline
                )
                .safeAreaInset(edge: .bottom, spacing: 0) {
                    Color.clear.frame(height: MonacoTheme.Size.tabBar + MonacoTheme.Space.s)
                }
                .modifier(HomeTopBar(side: .constant(.feed)))
                .navigationDestination(for: AnyAppRoute.self) { $0.destination() }
            }
            .defaultScrollAnchor(SampleScrollAnchor.requested(by: SampleScrollAnchor.flag))
        }
    }
}

struct FeedSampleTabFrame<Content: View>: View {
    @ViewBuilder let content: Content
    @State private var hidesTabBar = false

    var body: some View {
        content
            .onPreferenceChange(MonacoTabBarHiddenKey.self) { hidesTabBar = $0 }
            .overlay {
                if !hidesTabBar { MainTabBar(selection: .constant(.home)) {} }
            }
    }
}
#endif
