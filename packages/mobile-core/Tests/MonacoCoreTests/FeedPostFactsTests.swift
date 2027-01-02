import MonacoAPI
import MonacoCore
import XCTest

final class FeedPostFactsTests: XCTestCase {
    private typealias Item = Components.Schemas.FeedItem

    private let now = Date(timeIntervalSinceReferenceDate: 800_000_000)

    func testAnOpenProposalReadsAsTheFrameDraws() {
        let facts = FeedPostFacts(proposal(), now: now)
        XCTAssertEqual(facts.lead, .person(name: "Maya", photoURL: nil, userID: "00000000-0000-7000-8000-0000000fb001"))
        XCTAssertEqual(facts.place, "Weekend investors \u{00B7} 2h")
        XCTAssertEqual(facts.words, "Earnings next week.")
        XCTAssertEqual(facts.trade?.title, "Buy AAPL")
        XCTAssertEqual(facts.trade?.note, "4h left to vote")
        XCTAssertEqual(facts.trade?.amount, "$500")
        XCTAssertNil(facts.trade?.returnBps)
        XCTAssertEqual(
            facts.spoken,
            "Maya, Weekend investors, 2 hours ago. Earnings next week. Buy AAPL, 500 dollars. 4h left to vote.")
    }

    func testNoPostTellsTheVoteTotals() {
        for status in ["open", "passed", "failed", "withdrawn"] {
            var item = proposal()
            item.status = status
            item.tally = .init(yes: 41, no: 17, voters: 80, needed: 50)
            let facts = FeedPostFacts(item, now: now)
            for text in [facts.spoken, facts.trade?.note ?? ""] {
                XCTAssertFalse(text.contains("41") || text.contains("17"), "\(status): \(text)")
            }
        }
    }

    func testAnAmountDropsTheCentsOnlyWhenThereAreNone() {
        XCTAssertEqual(amount(micros: 400_500_000), "$400.50")
        XCTAssertEqual(amount(micros: 1_200_000_000), "$1,200")
    }

    func testASellBySharesNamesTheShares() {
        var item = proposal()
        item.action = "sell"
        item.symbol = "TSLAx"
        item.usdcMicros = nil
        item.tokenAmount = 200_000_000
        item.tokenDecimals = 8
        let facts = FeedPostFacts(item, now: now)
        XCTAssertEqual(facts.trade?.title, "Sell TSLA")
        XCTAssertEqual(facts.trade?.amount, "2 shares")
    }

    func testAPreIPOProposalCarriesItsTag() {
        var item = proposal()
        item.symbol = "OPENAI"
        item.assetName = "OpenAI"
        item.assetKind = .preIpo
        let trade = FeedPostFacts(item, now: now).trade
        XCTAssertEqual(trade?.title, "Buy OpenAI")
        XCTAssertEqual(trade?.note, "Pre-IPO \u{00B7} 4h left to vote")
    }

    func testAClosedProposalNamesItsOutcome() {
        let notes = [
            "passed": "Passed", "execution_failed": "Passed", "failed": "Didn\u{2019}t pass",
            "expired": "Didn\u{2019}t pass", "withdrawn": "Withdrawn", "voided": "Voided",
        ]
        for (status, note) in notes {
            var item = proposal()
            item.status = status
            XCTAssertEqual(FeedPostFacts(item, now: now).trade?.note, note, status)
        }
        XCTAssertEqual(FeedPostFacts(proposal(endsIn: -5), now: now).trade?.note, "Voting closed")
    }

    func testAJoinAndAStartNameTheCabalOnceInTheWords() {
        let join = FeedPostFacts(item(at: 4, age: 3 * 86_400), now: now)
        XCTAssertEqual(join.name, "Sam")
        XCTAssertEqual(join.place, "3d")
        XCTAssertEqual(join.words, "Joined Weekend investors")
        XCTAssertNil(join.trade)
        XCTAssertEqual(join.spoken, "Sam, 3 days ago. Joined Weekend investors.")
        XCTAssertEqual(FeedPostFacts(item(at: 3, age: 60), now: now).words, "Started Weekend investors")
    }

    func testAReplyShowsItsWordsOverTheTradeItAnswers() {
        var item = proposal()
        item.kind = "reply"
        item.action = "sell"
        item.body = "Fine, half next week then."
        let facts = FeedPostFacts(item, now: now)
        XCTAssertEqual(facts.words, "Fine, half next week then.")
        XCTAssertEqual(facts.trade?.title, "Sell AAPL")
        XCTAssertEqual(facts.trade?.note, "In reply to this proposal")
    }

    func testAPostWithNoTradeAndNoWordsFallsBackToTheServerTitle() {
        let facts = FeedPostFacts(item(at: 1, age: 3600), now: now)
        XCTAssertNil(facts.trade)
        XCTAssertEqual(facts.words, "Weekend investors bought $250 of NVDAx")
    }

    func testAPostWithNoActorIsHeadedByItsCabalNamedOnce() {
        var item = item(at: 1, age: 60)
        item.actorId = nil
        let facts = FeedPostFacts(item, now: now)
        XCTAssertEqual(facts.lead, .cabal(name: "Weekend investors", pictureURL: nil, cabalID: item.cabalId))
        XCTAssertEqual(facts.place, "1m")
    }

    func testAgeIsCompactThenADate() {
        XCTAssertEqual(age(30), "now")
        XCTAssertEqual(age(5 * 60), "5m")
        XCTAssertEqual(age(2 * 3600), "2h")
        XCTAssertEqual(age(3 * 86_400), "3d")
        let old = now.addingTimeInterval(-10 * 86_400)
        XCTAssertEqual(age(10 * 86_400), RelativeTimeFormatter.label(date: old, now: now))
    }

    private func age(_ seconds: TimeInterval) -> String {
        FeedPostFacts(item(at: 4, age: seconds), now: now).age
    }

    private func amount(micros: Int64) -> String? {
        var item = proposal()
        item.usdcMicros = micros
        return FeedPostFacts(item, now: now).trade?.amount
    }

    private func proposal(endsIn: TimeInterval = 4 * 3600 + 60) -> Item {
        var item = item(at: 0, age: 2 * 3600)
        item.body = " Earnings next week.\n"
        item.action = "buy"
        item.usdcMicros = 500_000_000
        item.expiresAt = now.addingTimeInterval(endsIn)
        return item
    }

    private func item(at index: Int, age: TimeInterval) -> Item {
        var item = Item.samples[index]
        item.createdAt = now.addingTimeInterval(-age)
        item.updatedAt = item.createdAt
        return item
    }
}
