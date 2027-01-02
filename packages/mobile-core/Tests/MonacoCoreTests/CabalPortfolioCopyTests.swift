import Foundation
import MonacoAPI
import MonacoCore
import XCTest

final class CabalPortfolioCopyTests: XCTestCase {
    private let utc: Calendar = {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = .gmt
        return calendar
    }()
    private let locale = Locale(identifier: "en_US_POSIX")
    private let now = Date(timeIntervalSince1970: 1_790_000_000)

    private func trade(
        _ status: Components.Schemas.ProposalStatus, kind: Components.Schemas.ProposalKind = .buy
    ) -> CabalTradeRow? {
        var proposal = Components.Schemas.Proposal.sample(status: status, kind: kind)
        proposal.symbol = "NVDAx"
        proposal.usdcMicros = 2_888_000_000
        proposal.createdAt = now.addingTimeInterval(-86_400)
        return CabalTradeRow(ProposalSummary(proposal), now: now, calendar: utc, locale: locale)
    }

    func testAFilledBuyReadsBoughtWithItsDayAndAmount() throws {
        let row = try XCTUnwrap(trade(.executed))
        XCTAssertEqual(row.title, "Bought NVDA")
        XCTAssertEqual(row.amount, "$2,888.00")
        XCTAssertTrue(row.isDone)
        XCTAssertFalse(row.detail.isEmpty)
    }

    func testAFailedSellReadsDidntPassWithACross() throws {
        let row = try XCTUnwrap(trade(.failed, kind: .sell))
        XCTAssertEqual(row.title, "Sell NVDA")
        XCTAssertEqual(row.detail, "Didn't pass")
        XCTAssertFalse(row.isDone)
    }

    func testAnOpenProposalIsNotATrade() {
        XCTAssertNil(trade(.open))
    }

    func testRuleFactsNameWhatPassesAndWhoVotes() {
        var cabal = Components.Schemas.Cabal.sample(role: "member")
        cabal.memberCount = 8
        cabal.voterCount = 8
        let facts = CabalRulesRows.facts(cabal)
        XCTAssertEqual(facts.map(\.title), ["To pass", "Votes stay open", "Who votes", "Started"])
        XCTAssertEqual(facts[2].value, "Everyone")
        cabal.voterCount = 5
        XCTAssertEqual(CabalRulesRows.facts(cabal)[2].value, "5 of 8")
    }

    private func curve(navs: [Int64], pnls: [Int64]) -> ValueCurve {
        ValueCurve(
            samples: zip(navs, pnls).enumerated().map { index, pair in
                ValueCurve.Sample(
                    at: Date(timeIntervalSince1970: Double(index) * 86_400), value: 20_000_000_000, pnl: pair.1,
                    nav: pair.0)
            })
    }

    func testTheTreasuryLineShowsDollarsAndPercentWhenBothRise() {
        let change = CabalHeaderCopy.treasuryChange(
            curve(navs: [1_000_000, 1_047_000], pnls: [0, 900_000_000]))
        XCTAssertEqual(change?.text, "+$900.00 \u{00B7} 4.7%")
        XCTAssertEqual(change?.direction, .up)
    }

    func testTheTreasuryLineDropsTheDollarsWhenTheyDisagreeWithThePercent() {
        let change = CabalHeaderCopy.treasuryChange(
            curve(navs: [1_000_000, 990_000], pnls: [0, 50_000_000]))
        XCTAssertEqual(change?.text, "\u{2212}1.0%")
        XCTAssertEqual(change?.direction, .down)
    }

    func testNoTreasuryLineWithoutAHistory() {
        XCTAssertNil(CabalHeaderCopy.treasuryChange(nil))
    }
}
