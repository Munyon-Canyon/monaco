import MonacoCore
import SwiftUI

enum HomeTab: TabContent {
    static let title = "Home"
    static let systemImage = "house"
    static let accessibilityIdentifier = "tab-home"

    static func root() -> some View {
        HomeTabRoot()
    }
}

enum HomeSide: CaseIterable {
    case portfolio, feed

    var title: String {
        switch self {
        case .portfolio: "Portfolio"
        case .feed: "Feed"
        }
    }

    var accessibilityIdentifier: String {
        switch self {
        case .portfolio: "home-side-portfolio"
        case .feed: "home-side-feed"
        }
    }
}

private struct HomeTabRoot: View {
    @Environment(AppEnvironment.self) private var environment
    @State private var refresh = ScreenRefresh()
    @State private var hasOpenedFeed = false
    @State private var scrolledSides: Set<HomeSide> = []

    var body: some View {
        @Bindable var navigator = environment.navigator
        GeometryReader { screen in
            ScrollView(.horizontal) {
                HStack(spacing: 0) {
                    ForEach(HomeSide.allCases, id: \.self) { side in
                        page(side)
                            .safeAreaPadding(screen.safeAreaInsets)
                            .containerRelativeFrame(.horizontal)
                            .onScrollGeometryChange(for: Bool.self) {
                                $0.contentOffset.y + $0.contentInsets.top > 1
                            } action: { _, isScrolled in
                                if isScrolled { scrolledSides.insert(side) } else { scrolledSides.remove(side) }
                            }
                            .environment(\.isPageShowing, side == navigator.homeSide)
                            .accessibilityElement(children: .contain)
                            .accessibilityHidden(side != navigator.homeSide)
                    }
                }
                .scrollTargetLayout()
            }
            .scrollTargetBehavior(.paging)
            .defaultScrollAnchor(navigator.homeSide == .feed ? .topTrailing : .topLeading, for: .initialOffset)
            .scrollPosition(id: Binding(get: { navigator.homeSide }, set: { navigator.homeSide = $0 ?? .portfolio }))
            .scrollIndicators(.hidden)
            .softTopEdge(isHidden: !scrolledSides.contains(navigator.homeSide))
            .ignoresSafeArea()
        }
        .monacoCanvas()
        .onChange(of: navigator.homeSide, initial: true) { _, side in
            if side == .feed { hasOpenedFeed = true }
        }
        .modifier(HomeTopBar(side: $navigator.homeSide))
    }

    @ViewBuilder private func page(_ side: HomeSide) -> some View {
        switch side {
        case .portfolio:
            HomeScreen()
                .environment(refresh)
                .refreshable { await refresh.run() }
                .monacoFrameStats("Home")
        case .feed:
            if hasOpenedFeed {
                FeedView().analyticsScreen("feed")
            } else {
                MonacoTheme.canvas
            }
        }
    }
}

extension View {
    @ViewBuilder fileprivate func softTopEdge(isHidden: Bool) -> some View {
        if #available(iOS 26, *) {
            scrollEdgeEffectStyle(.soft, for: .top).scrollEdgeEffectHidden(isHidden, for: .top)
        } else {
            toolbarBackground(isHidden ? .hidden : .visible, for: .navigationBar)
        }
    }
}

struct HomeTopBar: ViewModifier {
    @Binding var side: HomeSide

    func body(content: Content) -> some View {
        content
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) { HomeProfileButton() }
                    .withoutGlass()
                ToolbarItem(placement: .principal) {
                    MonacoSegmented(
                        HomeSide.allCases, selection: $side, layout: .toolbar,
                        identifier: { $0.accessibilityIdentifier }, label: { $0.title })
                }
                ToolbarItem(placement: .topBarTrailing) { HomeBellButton() }
                    .withoutGlass()
            }
    }
}

private struct HomeProfileButton: View {
    @Environment(AppEnvironment.self) private var environment

    var body: some View {
        let profile = environment.sessionStore.profile
        Button {
            environment.navigator.selectedTab = .profile
        } label: {
            MonacoAvatar(
                photoURL: profile?.photoURL?.absoluteString,
                displayName: profile?.displayName ?? "",
                size: MonacoRowLayout.baseMarkSize,
                seed: environment.viewer?.userID
            )
            .contentShape(Circle())
        }
        .buttonStyle(.monacoPlain)
        .accessibilityLabel("Profile")
        .accessibilityIdentifier("home-profile-button")
    }
}
