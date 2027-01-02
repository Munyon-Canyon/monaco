import MonacoCore
import SwiftUI

@Observable
@MainActor
final class AppNavigator {
    var selectedTab: MainTab = .home
    var homePath: [AnyAppRoute] = []
    var homeSide: HomeSide = .portfolio
    var cabalsPath: [AnyAppRoute] = []
    var stocksPath: [AnyAppRoute] = []
    var profilePath: [AnyAppRoute] = []
    var deposit: DepositRequest?
    var visibleChatCabalID: String?
    var voteHold: VoteHoldRequest?
    var ledger: LedgerRoute?
    var signedOutLanding: InviteLandingRoute?
    var tabBadges: [MainTab: Int] = [:]
    private var pagesHidingTabBar: Set<TabPage> = []

    private struct TabPage: Hashable {
        let tab: MainTab
        let route: AnyAppRoute?
    }

    var showsTabBar: Bool {
        !pagesHidingTabBar.contains(TabPage(tab: selectedTab, route: path(for: selectedTab).last))
    }

    var openCabalID: String? {
        path(for: selectedTab).last?.value(as: CabalRoute.self)?.id
    }

    func setTabBarHidden(_ isHidden: Bool, on route: AnyAppRoute?, in tab: MainTab) {
        let page = TabPage(tab: tab, route: route)
        if isHidden { pagesHidingTabBar.insert(page) } else { pagesHidingTabBar.remove(page) }
    }

    func openFeed() {
        homePath = []
        homeSide = .feed
        selectedTab = .home
    }

    func reset() {
        selectedTab = .home
        homePath = []
        homeSide = .portfolio
        cabalsPath = []
        stocksPath = []
        profilePath = []
        deposit = nil
        voteHold = nil
        ledger = nil
        signedOutLanding = nil
    }

    func path(for tab: MainTab) -> [AnyAppRoute] {
        switch tab {
        case .home: homePath
        case .cabals: cabalsPath
        case .stocks: stocksPath
        case .profile: profilePath
        }
    }

    func open(_ route: some AppRoute, in tab: MainTab) {
        selectedTab = tab
        let path = binding(for: tab)
        let wrapped = AnyAppRoute(route)
        guard path.wrappedValue.last != wrapped else { return }
        path.wrappedValue.append(wrapped)
    }

    func presentDeposit(prefillMicros: Int64? = nil, cabalID: String? = nil) {
        deposit = DepositRequest(prefillMicros: prefillMicros, cabalID: cabalID)
    }

    func presentVoteHold(proposalID: String, pick: ProposalBallot?) {
        deposit = nil
        ledger = nil
        voteHold = VoteHoldRequest(proposalID: proposalID, pick: pick)
    }

    func presentLedger(week: String) {
        deposit = nil
        voteHold = nil
        ledger = LedgerRoute(week: week)
    }

    func presentSignedOutLanding(_ route: InviteLandingRoute) {
        signedOutLanding = InviteLandingRoute(
            code: route.code, cabalID: route.cabalID, onSignIn: { [weak self] in self?.dismissSignedOutLanding() })
    }

    func dismissSignedOutLanding() {
        signedOutLanding = nil
    }

    func dismissVoteHold() {
        voteHold = nil
    }

    func continueDeposit(with route: AnyAppRoute) {
        deposit = nil
        let path = binding(for: selectedTab)
        guard path.wrappedValue.last != route else { return }
        path.wrappedValue.append(route)
    }

    func open(cabalID: String, then route: some AppRoute, in tab: MainTab) {
        open(chain: [CabalRoute(id: cabalID), route], in: tab)
    }

    func openTransaction(cabalID: String, transactionID: String, in tab: MainTab) {
        open(cabalID: cabalID, then: TransactionRoute(cabalID: cabalID, transactionID: transactionID), in: tab)
    }

    func open(chain: [any AppRoute], in tab: MainTab) {
        guard let first = chain.first else { return }
        selectedTab = tab
        let path = binding(for: tab)
        var rest = chain.dropFirst().map { AnyAppRoute($0) }
        if let open = path.wrappedValue.lastIndex(of: AnyAppRoute(first)) {
            path.wrappedValue.removeSubrange((open + 1)...)
        } else {
            rest.insert(AnyAppRoute(first), at: 0)
        }
        path.wrappedValue.append(contentsOf: rest)
    }

    func select(_ tab: MainTab) {
        if tab == selectedTab {
            binding(for: tab).wrappedValue = []
        } else {
            selectedTab = tab
        }
    }

    func closeProposeFlow(in tab: MainTab) {
        let path = binding(for: tab)
        guard
            let start = path.wrappedValue.lastIndex(where: {
                $0.is(ProposeRoute.self) || $0.is(ProposeFromAssetRoute.self)
            })
        else { return }
        path.wrappedValue.removeSubrange(start...)
    }

    func closeCabal(id: String, in tab: MainTab) {
        let path = binding(for: tab)
        let routes = Set(CabalTab.allCases.map { AnyAppRoute(CabalRoute(id: id, tab: $0)) })
        guard let cabal = path.wrappedValue.lastIndex(where: routes.contains) else { return }
        path.wrappedValue.removeSubrange(cabal...)
    }

    func binding(for tab: MainTab) -> Binding<[AnyAppRoute]> {
        switch tab {
        case .home:
            Binding(get: { self.homePath }, set: { self.homePath = $0 })
        case .cabals:
            Binding(get: { self.cabalsPath }, set: { self.cabalsPath = $0 })
        case .stocks:
            Binding(get: { self.stocksPath }, set: { self.stocksPath = $0 })
        case .profile:
            Binding(get: { self.profilePath }, set: { self.profilePath = $0 })
        }
    }
}
