import MonacoAPI
import MonacoCore
import MonacoTestClock
import XCTest

@MainActor
final class FeedPreviewTests: XCTestCase {
    func testTheItemsHarnessShowsNoPriceMovesInAnyScope() async {
        let model = FeedModel.preview(.items, clock: TestClock())
        await model.load()
        let all = model.items.map(\.id)
        XCTAssertFalse(model.items.map(\.kind).contains("price_move"))
        await model.select(.following)
        XCTAssertEqual(model.items.map(\.id), all)
    }

    func testTheItemsHarnessKeepsAReaction() async throws {
        let model = FeedModel.preview(.items, clock: TestClock())
        await model.load()
        let item = try XCTUnwrap(model.items.first)
        await model.react("🔥", on: item)
        let updated = try XCTUnwrap(model.items.first { $0.id == item.id })
        let fire = try XCTUnwrap(model.reactions(for: updated).first { $0.emoji == "🔥" })
        XCTAssertTrue(fire.mine)
        XCTAssertEqual(fire.count, 1)
    }

    func testThePollHarnessKeepsAPostedPollAndItsVote() async throws {
        let model = FeedItemDetailModel.preview(.poll, clock: TestClock())
        await model.load()
        let sent = await model.comments.post(
            CommentDraft(text: ""),
            attachment: .poll(.init(kind: .poll, question: "Which first?", options: ["Apple", "Tesla"])))
        XCTAssertTrue(sent)
        let posted = try XCTUnwrap(model.comments.rows.last)

        let voted = try await PreviewPollVoting().vote(commentID: posted.id, position: 1)
        XCTAssertEqual(voted.options.map(\.count), [0, 1])
        XCTAssertEqual(voted.myPosition, 1)
        let withdrawn = try await PreviewPollVoting().withdraw(commentID: posted.id)
        XCTAssertEqual(withdrawn.options.map(\.count), [0, 0])
        XCTAssertNil(withdrawn.myPosition)
    }

    func testThePnlPrivateHarnessHidesEveryPersonsReturn() async {
        let model = FeedModel.preview(.pnlPrivate, clock: TestClock())
        await model.load()
        for item in model.items {
            XCTAssertEqual(item.returnPrivate, item.actorId != nil, item.title)
            if item.returnPrivate { XCTAssertNil(item.return1mBps, item.title) }
        }
    }

    func testTheLoadMoreFailedHarnessFailsTheFirstRetryOnlyOnce() async {
        let model = FeedModel.preview(.loadMoreFailed, clock: TestClock())
        await model.load()
        let first = model.items.count
        await model.loadMore()
        XCTAssertTrue(model.loadMoreFailed)
        XCTAssertEqual(model.items.count, first)
        await model.loadMore()
        XCTAssertFalse(model.loadMoreFailed)
        XCTAssertEqual(model.items.count, first + 1)
    }

    func testTheEmptyAndFailedHarnessesShowTheirStates() async {
        let empty = FeedModel.preview(.empty, clock: TestClock())
        await empty.load()
        XCTAssertEqual(empty.phase, .empty)
        let failed = FeedModel.preview(.failed, clock: TestClock())
        await failed.load()
        guard case .failed = failed.phase else { return XCTFail("expected failure, got \(failed.phase)") }
    }

    func testTheFollowsNobodyHarnessAsksToFollowInTheFollowingScope() async {
        let model = FeedModel.preview(.followsNobody, clock: TestClock())
        await model.load()
        XCTAssertEqual(model.phase, .empty)
        await model.select(.following)
        XCTAssertEqual(model.phase, .followsNobody)
    }

    func testTheSuggestedPeopleAreTheOnesTheFrameDraws() async {
        let people = FeedPeopleModel.preview()
        await people.load()
        XCTAssertEqual(people.people?.map(\.name), ["Mia", "Leo", "Rex", "Kai"])
        await people.toggle(people.people?.first?.id ?? "")
        XCTAssertEqual(people.people?.first?.followedByMe, true)
        await people.toggle(people.people?.first?.id ?? "")
        XCTAssertEqual(people.people?.first?.followedByMe, false)
    }
}

@MainActor
final class FeedItemDetailPreviewTests: XCTestCase {
    func testTheReadyHarnessLoadsThePostAndItsDiscussion() async {
        let model = FeedItemDetailModel.preview(.ready, clock: TestClock())
        await model.load()
        XCTAssertEqual(model.item?.title, "Kai's sale of $480 of AAPL in Tech Titans passed 3–1")
        XCTAssertEqual(model.comments.rows.map(\.id), ["c1", "c2", "c3"])
        XCTAssertEqual(model.comments.placeholder, "Reply to Kai")
        XCTAssertEqual(model.author?.phase, .loaded)
        XCTAssertTrue(model.comments.canComment)
    }

    func testTheEmptyHarnessHasNoComments() async {
        let model = FeedItemDetailModel.preview(.empty, clock: TestClock())
        await model.load()
        XCTAssertEqual(model.comments.phase, .empty)
    }

    func testTheUnavailableHarnessIsA404() async {
        let model = FeedItemDetailModel.preview(.unavailable, clock: TestClock())
        await model.load()
        guard case .problem(let problem) = model.itemError else {
            return XCTFail("expected a problem, got \(String(describing: model.itemError))")
        }
        XCTAssertEqual(problem.status, 404)
    }

    func testTheFailedHarnessRefusesAPost() async {
        let model = FeedItemDetailModel.preview(.failed, clock: TestClock())
        await model.load()
        let posted = await model.comments.post(CommentDraft(text: "Count me in."))
        XCTAssertFalse(posted)
    }

    func testTheLoganPostHarnessShowsLogansSaleWithFiveReplies() async {
        for mode in [FeedItemDetailModel.PreviewMode.logan, .end] {
            let model = FeedItemDetailModel.preview(mode, clock: TestClock())
            await model.load()
            XCTAssertEqual(model.item?.actorName, "Logan")
            XCTAssertEqual(model.item?.reactions.map(\.emoji), ["💰", "🙌"])
            XCTAssertEqual(model.comments.commentCount, 5)
        }
    }
}
