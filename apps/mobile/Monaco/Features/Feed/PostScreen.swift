import MonacoAPI
import MonacoCore
import SwiftUI

nonisolated struct FeedItemRoute: AppRoute {
    let itemID: String
    var anchorCommentID: String?

    @MainActor func destination() -> PostScreen {
        PostScreen(itemID: itemID, anchorCommentID: anchorCommentID)
    }
}

struct PostScreen: View {
    let itemID: String
    var anchorCommentID: String?
    var startsAtEnd = false

    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @State private var model: FeedItemDetailModel?
    @State private var feed: FeedModel?
    private let makeModel: @MainActor (AppEnvironment, String, String?) -> FeedItemDetailModel
    private let makeFeed: @MainActor (AppEnvironment) -> FeedModel

    init(
        itemID: String,
        anchorCommentID: String? = nil,
        startsAtEnd: Bool = false,
        makeModel: @escaping @MainActor (AppEnvironment, String, String?) -> FeedItemDetailModel =
            PostScreen.liveModel,
        makeFeed: @escaping @MainActor (AppEnvironment) -> FeedModel = PostScreen.liveFeed
    ) {
        self.itemID = itemID
        self.anchorCommentID = anchorCommentID
        self.startsAtEnd = startsAtEnd
        self.makeModel = makeModel
        self.makeFeed = makeFeed
    }

    var body: some View {
        ZStack {
            MonacoTheme.canvas.ignoresSafeArea()
            if let model, let feed {
                PostContent(model: model, feed: feed, startsAtEnd: startsAtEnd)
            }
        }
        .navigationTitle(PostCopy.title)
        .navigationBarTitleDisplayMode(.inline)
        .monacoTabBarHidden()
        .toolbar {
            ToolbarItem(placement: .principal) {
                Text(PostCopy.title)
                    .font(MonacoTheme.Typo.headline)
                    .foregroundStyle(MonacoTheme.primaryText)
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("feed-item-detail")
        .task {
            let model = preparedModel()
            await model.load()
            await model.observe()
        }
        .onChange(of: model?.anchorMissingTick) { _, tick in
            if tick != nil, tick != 0 { toasts.current = MonacoToast(message: FeedItemDetailModel.anchorMissing) }
        }
        .onScreenVisibilityChange { model?.setVisible($0) }
    }

    private func preparedModel() -> FeedItemDetailModel {
        if let model { return model }
        let created = makeModel(environment, itemID, anchorCommentID)
        model = created
        feed = makeFeed(environment)
        return created
    }

    static func liveModel(_ environment: AppEnvironment, itemID: String, anchorCommentID: String?)
        -> FeedItemDetailModel
    {
        FeedItemDetailModel(
            itemID: itemID, anchorCommentID: anchorCommentID, viewerID: environment.viewer?.userID,
            api: environment.api, hints: environment.hints, clock: ContinuousClock())
    }

    static func liveFeed(_ environment: AppEnvironment) -> FeedModel {
        FeedModel(api: environment.api, viewerID: nil, hints: environment.hints, clock: ContinuousClock())
    }
}

enum PostCopy {
    static let title = "Post"
}

enum PostMetrics {
    static let round: CGFloat = 44
    static let endGap: CGFloat = 40
    static let avatar: CGFloat = 48
    static let leadTracking: CGFloat = -0.4
}

enum FeedPostPhase: Equatable {
    case loading
    case ready(Components.Schemas.FeedItem)
    case unavailable
    case failed

    @MainActor
    init(_ model: FeedItemDetailModel) {
        if let item = model.item {
            self = .ready(item)
        } else if case .problem(let problem) = model.itemError, [403, 404].contains(problem.status) {
            self = .unavailable
        } else if model.itemError != nil {
            self = .failed
        } else {
            self = .loading
        }
    }
}

private struct PostContent: View {
    let model: FeedItemDetailModel
    let feed: FeedModel
    let startsAtEnd: Bool

    @Environment(\.dismiss) private var dismiss
    private let endID = "post-end"

    var body: some View {
        let phase = FeedPostPhase(model)
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    content(phase)
                    Color.clear.frame(height: 0).id(endID)
                }
            }
            .contentMargins(.bottom, PostMetrics.endGap, for: .scrollContent)
            .scrollDismissesKeyboard(.interactively)
            .environment(\.sectionScrollProxy, proxy)
            .refreshable { await model.refresh() }
            .dockedComposer {
                if phase != .unavailable, phase != .failed {
                    CommentComposerBar(model: model.comments, offersPoll: true)
                }
            }
            .onChange(of: model.comments.lastPostedID) { _, id in
                guard let id else { return }
                withAnimation { proxy.scrollTo(id, anchor: .center) }
            }
            .task(id: model.comments.phase) { await scrollToEnd(proxy) }
        }
        .monacoCanvas()
        .environment(\.canvasHasOrbs, false)
    }

    private func scrollToEnd(_ proxy: ScrollViewProxy) async {
        guard startsAtEnd, model.comments.phase == .loaded else { return }
        for _ in 0..<3 {
            try? await Task.sleep(for: .milliseconds(400))
            proxy.scrollTo(endID, anchor: .bottom)
        }
    }

    @ViewBuilder private func content(_ phase: FeedPostPhase) -> some View {
        switch phase {
        case .loading:
            VStack(alignment: .leading, spacing: 0) {
                PostSkeleton()
                MonacoRule(color: MonacoTheme.hairline)
                thread
            }
        case .ready(let item):
            VStack(alignment: .leading, spacing: 0) {
                PostBody(item: item, author: model.author)
                PostReactionsSlot(item: item, model: feed, onReply: { model.reply() })
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                    .padding(.top, MonacoTheme.Space.m)
                    .padding(.bottom, MonacoTheme.Space.titleGap)
                MonacoRule(color: MonacoTheme.hairline)
                thread
            }
        case .unavailable:
            EmptyState(
                title: "This update isn’t available",
                message: "It may have been removed, or you may no longer have permission to view it.",
                actionTitle: "Back to feed", systemImage: MonacoIcon.lock.symbol, action: { dismiss() }
            )
            .accessibilityIdentifier("feed-item-unavailable")
        case .failed:
            EmptyState(
                title: "Couldn’t load this view",
                message: "Your existing information hasn’t been changed. Try again when your connection is available.",
                actionTitle: "Try again", actionIdentifier: "feed-item-detail-error",
                systemImage: MonacoIcon.offline.symbol, action: { Task { await model.load() } }
            )
        }
    }

    private var thread: some View {
        CommentThreadView(model: model.comments, showsHeader: false)
            .padding(.top, MonacoTheme.Space.s)
    }
}

private struct PostBody: View {
    let item: Components.Schemas.FeedItem
    let author: UserProfileModel?

    @Environment(ToastCenter.self) private var toasts
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        let facts = FeedPostFacts(item, now: Date())
        VStack(alignment: .leading, spacing: MonacoTheme.Space.sm) {
            header(facts)
            VStack(alignment: .leading, spacing: MonacoTheme.Space.l) {
                if let words = facts.words {
                    Text(words)
                        .font(MonacoTheme.Typo.lead)
                        .tracking(PostMetrics.leadTracking)
                        .foregroundStyle(MonacoTheme.primaryText)
                        .fixedSize(horizontal: false, vertical: true)
                        .monacoPrivate()
                }
                if let trade = facts.trade { FeedTradeBox(trade: trade, showsChart: true) }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(facts.spoken)
            .accessibilityIdentifier("feed-cell-\(item.id)")
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .padding(.top, MonacoTheme.Space.s)
        .onChange(of: author?.toastTick) { _, tick in
            if let tick, tick > 0, let error = author?.lastError { toasts.show(error) }
        }
    }

    private func header(_ facts: FeedPostFacts) -> some View {
        let layout =
            dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: MonacoTheme.Space.s))
            : AnyLayout(HStackLayout(spacing: MonacoTheme.Space.sm))
        return layout {
            if let route = leadRoute(facts.lead) {
                NavigationLink(value: route) { byline(facts) }
                    .buttonStyle(.monacoPlain)
            } else {
                byline(facts)
            }
            if let author, author.phase == .loaded, !author.blockedByMe {
                FeedFollowButton(
                    isFollowing: author.followedByMe, isBusy: author.isToggling(author.userID),
                    identifier: "post-follow"
                ) {
                    Task {
                        if author.followedByMe {
                            await author.unfollow(userID: author.userID)
                        } else {
                            await author.follow(userID: author.userID, source: "feed")
                        }
                    }
                }
            }
        }
    }

    private func leadRoute(_ lead: FeedPostFacts.Lead) -> AnyAppRoute? {
        switch lead {
        case .person(_, _, let userID): AnyAppRoute(UserProfileRoute(userID: userID))
        case .cabal(_, _, let cabalID): cabalID.map { AnyAppRoute(CabalRoute(id: $0)) }
        }
    }

    private func byline(_ facts: FeedPostFacts) -> some View {
        HStack(spacing: MonacoTheme.Space.sm) {
            FeedPostLead(lead: facts.lead, size: PostMetrics.avatar)
            VStack(alignment: .leading, spacing: 0) {
                Text(facts.name)
                    .font(MonacoTheme.Typo.headline)
                    .foregroundStyle(MonacoTheme.primaryText)
                Text(facts.place)
                    .font(MonacoTheme.Typo.subhead)
                    .foregroundStyle(MonacoTheme.secondaryText)
            }
            .multilineTextAlignment(.leading)
            .frame(maxWidth: .infinity, alignment: .leading)
            .monacoPrivate()
        }
        .contentShape(Rectangle())
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("post-author")
    }
}

private struct PostSkeleton: View {
    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
            HStack(spacing: MonacoTheme.Space.sm) {
                SkeletonBlock(
                    width: PostMetrics.avatar, height: PostMetrics.avatar, radius: PostMetrics.avatar / 2)
                VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
                    SkeletonFraction(SkeletonMetrics.rowSubtitleFraction) { SkeletonBar() }
                    SkeletonFraction(SkeletonMetrics.rowTitleFraction) { SkeletonBar() }
                }
            }
            SkeletonBlock(height: SkeletonMetrics.cardHeight, radius: MonacoTheme.Radius.box)
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Loading the post")
        .accessibilityIdentifier("feed-item-detail-loading")
    }
}
