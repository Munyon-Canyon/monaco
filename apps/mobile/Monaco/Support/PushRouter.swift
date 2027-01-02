import MonacoCore
import Observation

@MainActor
final class PushRouter {
    private let environment: AppEnvironment
    private let dismissPresented: @MainActor () async -> Void
    private var held: PushRoute?
    private var waiting: Task<Void, Never>?

    init(
        environment: AppEnvironment,
        dismissPresented: @escaping @MainActor () async -> Void = PresentedSheets.dismissAll
    ) {
        self.environment = environment
        self.dismissPresented = dismissPresented
    }

    func isShowing(chatCabalID: String) -> Bool {
        environment.navigator.visibleChatCabalID == chatCabalID
    }

    func isShowing(proposalID: String) -> Bool {
        let navigator = environment.navigator
        return navigator.voteHold?.proposalID == proposalID
            || navigator.path(for: navigator.selectedTab).last == AnyAppRoute(ProposalRoute(proposalID: proposalID))
    }

    func handle(_ route: PushRoute) {
        held = route
        guard environment.viewer != nil else {
            waitForSession()
            return
        }
        openHeld()
    }

    private func waitForSession() {
        guard waiting == nil else { return }
        waiting = Task {
            while environment.viewer == nil {
                await withCheckedContinuation { continuation in
                    withObservationTracking {
                        _ = environment.viewer
                    } onChange: {
                        continuation.resume()
                    }
                }
            }
            waiting = nil
            openHeld()
        }
    }

    private func openHeld() {
        guard let route = held else { return }
        held = nil
        Task {
            await dismissPresented()
            open(route)
        }
    }

    private func open(_ route: PushRoute) {
        let navigator = environment.navigator
        switch route {
        case .userProfile(let userID):
            navigator.open(UserProfileRoute(userID: userID), in: .home)
        case .chat(let cabalID):
            navigator.openChat(cabalID: cabalID)
        case .chatThread(let cabalID, let parentID):
            navigator.open(
                chain: [
                    CabalRoute(id: cabalID, tab: .chat),
                    ChatThreadRoute(cabalID: cabalID, parentID: parentID),
                ],
                in: .cabals
            )
        case .transaction(let txnID, let cabalID):
            navigator.openTransaction(cabalID: cabalID, transactionID: txnID, in: .cabals)
        case .proposal(let proposalID, let cabalID):
            navigator.open(cabalID: cabalID, then: ProposalRoute(proposalID: proposalID), in: .cabals)
        case .voteHold(let proposalID, _, let pick):
            navigator.presentVoteHold(proposalID: proposalID, pick: pick)
        case .ledger(let week):
            navigator.presentLedger(week: week)
        case .feedItem(let feedItemID):
            navigator.open(FeedItemRoute(itemID: feedItemID), in: .home)
        case .reply(let destination):
            navigator.open(reply: destination)
        case .cabal(let cabalID):
            navigator.open(chain: [CabalRoute(id: cabalID)], in: .cabals)
        case .joinRequests(let cabalID):
            navigator.open(cabalID: cabalID, then: MembersRoute(cabalID: cabalID), in: .cabals)
        case .home:
            navigator.selectedTab = .home
            navigator.homePath = []
        }
    }
}

extension AppNavigator {
    func openChat(cabalID: String) {
        let chat = AnyAppRoute(CabalRoute(id: cabalID, tab: .chat))
        let routes = Set(CabalTab.allCases.map { AnyAppRoute(CabalRoute(id: cabalID, tab: $0)) })
        guard let index = cabalsPath.lastIndex(where: routes.contains) else {
            return open(chain: [CabalRoute(id: cabalID, tab: .chat)], in: .cabals)
        }
        selectedTab = .cabals
        cabalsPath.replaceSubrange(index..., with: [chat])
    }

    func open(reply destination: ReplyDestination) {
        guard let proposalID = destination.proposalID else {
            open(FeedItemRoute(itemID: destination.feedItemID, anchorCommentID: destination.commentID), in: .home)
            return
        }
        let route = ProposalRoute(proposalID: proposalID, focus: .anchor(commentID: destination.commentID))
        if let cabalID = destination.cabalID {
            open(cabalID: cabalID, then: route, in: .cabals)
        } else {
            open(route, in: .cabals)
        }
    }
}
