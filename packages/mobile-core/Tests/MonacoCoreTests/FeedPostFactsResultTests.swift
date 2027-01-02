import MonacoAPI
import MonacoCore
import XCTest

final class FeedPostFactsResultTests: XCTestCase {
    private typealias Item = Components.Schemas.FeedItem
    private typealias Chart = Item.ChartPayload

    private let now = Date(timeIntervalSinceReferenceDate: 783_000_000)

    func testAFilledSaleSaysHowLongItWasHeldAndWhatItMade() {
        var item = result(1)
        item.body = "Taking the win before earnings."
        item.chart = chart(heldDays: 22)
        let facts = FeedPostFacts(item, now: now)
        XCTAssertEqual(facts.place, "Tech Titans \u{00B7} 5h")
        XCTAssertEqual(facts.trade?.title, "Sold AAPL")
        XCTAssertEqual(facts.trade?.note, "Held 3 weeks")
        XCTAssertEqual(facts.trade?.amount, "$480")
        XCTAssertEqual(facts.trade?.returnBps, 670)
        XCTAssertEqual(facts.trade?.chart.count, 3)
        XCTAssertEqual(
            facts.spoken,
            "Logan, Tech Titans, 5 hours ago. Taking the win before earnings. "
                + "Sold AAPL, 480 dollars, up 6.7 percent. Held 3 weeks.")
    }

    func testAHoldIsToldInItsLargestWholeUnit() {
        let notes = [
            0.5: "Held under a day", 1: "Held 1 day", 13: "Held 13 days", 14: "Held 2 weeks", 70: "Held 2 months",
        ]
        for (days, note) in notes {
            var item = result(1)
            item.chart = chart(heldDays: days)
            XCTAssertEqual(FeedPostFacts(item, now: now).trade?.note, note)
        }
    }

    func testAFilledBuyShowsWhatItFilledFor() {
        var item = result(0)
        item.filledUsdcMicros = 298_500_000
        let trade = FeedPostFacts(item, now: now).trade
        XCTAssertEqual(trade?.title, "Bought META")
        XCTAssertEqual(trade?.note, "Filled")
        XCTAssertEqual(trade?.amount, "$298.50")
        XCTAssertEqual(trade?.returnBps, 109)
    }

    func testALossIsSpokenAsDownAndAZeroAsUnchanged() {
        var item = result(1)
        item.returnBps = -210
        XCTAssertTrue(FeedPostFacts(item, now: now).spoken.contains("down 2.1 percent"))
        item.returnBps = 0
        XCTAssertTrue(FeedPostFacts(item, now: now).spoken.contains("unchanged"))
    }

    func testAPreIPOBuyNeverShowsAPercentOrAChart() {
        var item = result(2)
        item.returnBps = 500
        item.chart = chart(heldDays: 3)
        let trade = FeedPostFacts(item, now: now).trade
        XCTAssertEqual(trade?.title, "Bought OpenAI")
        XCTAssertNil(trade?.returnBps)
        XCTAssertEqual(trade?.chart, [])
    }

    func testAnUnfilledResultNeverReadsAsDone() {
        let states: [(Item.FillStatePayload?, String, Bool)] = [
            (nil, "Buying now", false), (.pending, "Buying now", false), (.partial, "Half filled", true),
            (.failed, "Didn\u{2019}t go through", true),
        ]
        for (fill, note, isWarning) in states {
            var item = result(0)
            item.fillState = fill
            let trade = FeedPostFacts(item, now: now).trade
            XCTAssertEqual(trade?.title, "Buy META")
            XCTAssertEqual(trade?.note, note)
            XCTAssertEqual(trade?.isWarning, isWarning, note)
            XCTAssertEqual(trade?.amount, "$300")
            XCTAssertNil(trade?.returnBps, note)
        }
        var selling = result(1)
        selling.fillState = .pending
        XCTAssertEqual(FeedPostFacts(selling, now: now).trade?.note, "Selling now")
    }

    func testAFailedVoteTradesNothing() {
        let trade = FeedPostFacts(result(4), now: now).trade
        XCTAssertEqual(trade?.title, "Sell TSLA")
        XCTAssertEqual(trade?.note, "Didn\u{2019}t pass")
        XCTAssertNil(trade?.returnBps)
    }

    private func result(_ index: Int) -> Item {
        var item = Item.results[index]
        item.createdAt = now.addingTimeInterval(-5 * 3600)
        item.updatedAt = item.createdAt
        return item
    }

    private func chart(heldDays: Double) -> Chart {
        let start = now.addingTimeInterval(-heldDays * 86_400)
        return Chart(
            points: (0..<3).map { .init(at: start.addingTimeInterval(Double($0) * 60), priceMicros: 100 + Int64($0)) },
            markers: [.init(at: start, side: .buy, priceMicros: 100), .init(at: now, side: .sell, priceMicros: 102)])
    }
}
