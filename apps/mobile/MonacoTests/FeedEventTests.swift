import Foundation
import MonacoAPI
import MonacoCore
import Testing

@testable import Monaco

struct FeedEventTests {
    private typealias Item = Components.Schemas.FeedItem

    @Test func thePostColumnStartsWhereTheGutterAvatarAndGapEnd() {
        #expect(FeedPostMetrics.gutter == MonacoTheme.Space.gutter)
        #expect(FeedPostMetrics.lead == 40)
        #expect(FeedPostMetrics.textColumn == 68)
    }

    @Test func aDestinationMapsToItsOneRoute() {
        #expect(FeedDestination.proposal(proposalID: "p1").route == AnyAppRoute(ProposalRoute(proposalID: "p1")))
        #expect(FeedDestination.post(itemID: "i1").route == AnyAppRoute(FeedItemRoute(itemID: "i1")))
    }
}

@MainActor
struct FeedPostPhaseTests {
    @Test func aPostLoadsThroughLoadingToReady() async {
        let model = FeedItemDetailModel.preview(.ready, clock: ContinuousClock())
        #expect(FeedPostPhase(model) == .loading)
        await model.load()
        guard case .ready(let item) = FeedPostPhase(model) else {
            Issue.record("the loaded post is not ready")
            return
        }
        #expect(item.id == model.itemID)
    }

    @Test func aMissingOrForbiddenPostIsUnavailable() async {
        let model = FeedItemDetailModel.preview(.unavailable, clock: ContinuousClock())
        await model.load()
        #expect(FeedPostPhase(model) == .unavailable)
    }

    @Test func anyOtherFailureIsATryAgain() async {
        let transport = StubTransport(scripted: [.failure(URLError(.notConnectedToInternet))])
        let model = FeedItemDetailModel(
            itemID: "item-1",
            api: APIClient(serverURL: testServerURL, tokens: StubTokenProvider(token: "token-1"), transport: transport),
            hints: FakeHintSource(), clock: ContinuousClock())
        await model.load()
        #expect(FeedPostPhase(model) == .failed)
    }
}
