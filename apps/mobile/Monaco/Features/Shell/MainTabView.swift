import MonacoCore
import SwiftUI

/// Post-auth frame. Tab chrome only — screens live in their feature folders.
struct MainTabView: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @Environment(\.accountRestricted) private var accountRestricted
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var isProposing = false

    var body: some View {
        @Bindable var navigator = environment.navigator
        @Bindable var pushPrePrompt = environment.pushPrePrompt
        TabView(selection: Binding(get: { navigator.selectedTab }, set: { navigator.select($0) })) {
            ForEach(MainTab.allCases) { tab in
                NavigationStack(path: navigator.binding(for: tab)) {
                    tab.root
                        .monacoCanvas()
                        .safeAreaInset(edge: .top, spacing: 0) {
                            if accountRestricted { AccountUnderReviewNotice() }
                        }
                        .analyticsScreen(String(describing: tab))
                        .tabBarPage(nil)
                        .tabRouteDestinations()
                }
                .toolbar(.hidden, for: .tabBar)
                .monacoToastCenter(toasts, isEnabled: tab == navigator.selectedTab)
                .tag(tab)
                .environment(\.hostMainTab, tab)
            }
        }
        .tint(MonacoTheme.tint)
        .overlay {
            if navigator.showsTabBar {
                MainTabBar(
                    selection: Binding(get: { navigator.selectedTab }, set: { navigator.select($0) }),
                    badges: navigator.tabBadges
                ) {
                    if let id = navigator.openCabalID {
                        navigator.open(ProposeRoute(cabalID: id), in: navigator.selectedTab)
                    } else {
                        isProposing = true
                    }
                }
                .transition(reduceMotion ? .opacity : .move(edge: .bottom).combined(with: .opacity))
            }
        }
        .animation(.easeOut(duration: MonacoTheme.Motion.change), value: navigator.showsTabBar)
        .environment(\.depositNavigator, navigator)
        .modifier(AccountBalanceHost())
        .task { await DeepLinkRouter.resumePending(navigator: navigator) }
        .preference(key: TabToastHostKey.self, value: true)
        // Each stack knows its tab (`hostMainTab`) and which one is showing, so screens in a tab
        // the member switched away from stop polling. See `pollWhileVisible`.
        .environment(\.selectedMainTab, navigator.selectedTab)
        .sheet(isPresented: $isProposing) {
            ProposeCabalSheet { id in
                isProposing = false
                if let id { navigator.open(ProposeRoute(cabalID: id), in: navigator.selectedTab) }
            }
        }
        .sheet(item: $navigator.deposit) { request in
            DepositView(prefillMicros: request.prefillMicros, cabalID: request.cabalID)
                .analyticsScreen("deposit")
        }
        .sheet(item: $navigator.voteHold) { request in
            VoteHoldSheet(request: request)
                .analyticsScreen("vote_hold")
        }
        .sheet(item: $navigator.ledger) { route in
            LedgerSheet(week: route.week)
                .analyticsScreen("ledger")
        }
        .sheet(isPresented: $pushPrePrompt.isPresented, onDismiss: pushPrePrompt.notNow) {
            PushPrePromptSheet(prompt: pushPrePrompt)
        }
    }
}

struct MainTabBar: View {
    @Binding var selection: MainTab
    var badges: [MainTab: Int] = [:]
    let propose: () -> Void

    var body: some View {
        MonacoTabBar(
            items: MainTab.allCases.map {
                .init(
                    tab: $0, title: $0.title, systemImage: $0.systemImage, identifier: $0.accessibilityIdentifier,
                    badge: badges[$0] ?? 0)
            },
            selection: $selection
        ) {
            MonacoGlassButton(
                systemImage: "plus", accessibilityLabel: "Propose", style: .go, size: .large, action: propose
            )
            .accessibilityIdentifier("tab-propose")
        }
        .padding(MonacoTheme.Size.tabBarMargin)
        .frame(maxHeight: .infinity, alignment: .bottom)
        .ignoresSafeArea(edges: .bottom)
    }
}

private struct TabBarPage: ViewModifier {
    let route: AnyAppRoute?
    @Environment(AppEnvironment.self) private var environment
    @Environment(\.hostMainTab) private var hostMainTab
    @State private var hidesTabBar = false

    func body(content: Content) -> some View {
        content
            .onPreferenceChange(MonacoTabBarHiddenKey.self) { hidesTabBar = $0 }
            .safeAreaInset(edge: .bottom, spacing: 0) {
                if hostMainTab != nil, !hidesTabBar {
                    Color.clear
                        .frame(height: MonacoTheme.Size.tabBar + MonacoTheme.Space.s)
                        .allowsHitTesting(false)
                }
            }
            .onChange(of: hidesTabBar, initial: true) { _, isHidden in
                guard let hostMainTab else { return }
                environment.navigator.setTabBarHidden(isHidden, on: route, in: hostMainTab)
            }
    }
}

struct AccountBalanceHost: ViewModifier {
    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @Environment(\.scenePhase) private var scenePhase

    func body(content: Content) -> some View {
        content
            .task {
                await environment.balance.loadIfNeeded()
                await environment.balance.observe()
            }
            .onChange(of: scenePhase) { _, phase in
                environment.balance.setVisible(phase == .active)
            }
            .onChange(of: environment.balance.balance) { previous, current in
                guard let current, let change = BalanceChange.detect(previous: previous, current: current) else {
                    return
                }
                Task { await environment.cardDeposit.balanceChanged(change) }
                toasts.show(success: change.message)
            }
            .onChange(of: environment.balance.failureTick) { _, _ in
                guard environment.balance.balance != nil, let error = environment.balance.lastError else { return }
                toasts.current = MonacoToast(message: BalanceSource.message(for: error))
            }
    }
}

extension View {
    fileprivate func tabBarPage(_ route: AnyAppRoute?) -> some View { modifier(TabBarPage(route: route)) }

    func tabRouteDestinations() -> some View {
        navigationDestination(for: AnyAppRoute.self) { route in
            route.destination()
                .tabBarPage(route)
                .monacoCanvas()
                .navigationBarTitleDisplayMode(.inline)
                .systemNavigationBackground()
        }
    }

    @ViewBuilder
    fileprivate func systemNavigationBackground() -> some View {
        if #available(iOS 26, *) {
            self
        } else {
            toolbarBackground(MonacoTheme.canvas, for: .navigationBar)
                .toolbarBackground(.visible, for: .navigationBar)
        }
    }
}
