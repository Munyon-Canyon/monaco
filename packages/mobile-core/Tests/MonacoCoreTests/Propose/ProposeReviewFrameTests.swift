import Foundation
import MonacoAPI
import XCTest

@testable import MonacoCore

@MainActor
final class ProposeReviewFrameTests: XCTestCase {
    private static let ruled = ProposeCabalInfo(
        name: "AC Capital", voters: "All 8 members", votingWindowShort: "6 hours", voterCount: 8, neededToPass: 5)

    private func spaceXProfile() throws -> PreIpoDetail.Profile {
        try XCTUnwrap(PreIpoDetail(.spaceX, locale: Locale(identifier: "en_US"))?.profile)
    }

    private func frameModel(kind: AssetKind = .stock, amount: Int64 = 400_000_000) -> ProposeReviewModel {
        let preview = ProposePreview(
            .init(
                quoteOutAmount: 182_000_000, advisoryCode: nil, advisoryMessage: nil,
                potValueMicros: 20_000_000_000, spendableCashMicros: 5_100_000_000))
        return ProposeReviewModel(
            service: ReviewService(), cabalID: "cabal", cabal: Self.ruled,
            draft: .buy(symbol: "NVDA", usdcMicros: amount, thesis: ""), preview: preview,
            trade: .buy(symbol: "NVDA", kind: kind, tokenDecimals: 8), buyName: "NVIDIA")
    }

    func testTheTradeRowReadsAsTheDrawing() async {
        let model = frameModel()

        XCTAssertEqual(model.tradeTitle, "Buy NVDA")
        XCTAssertEqual(model.tradeLine, "AC Capital · about 1.82 shares")
        XCTAssertEqual(model.tradeAmount, "$400")
        XCTAssertEqual(model.preIpoLedger, [])
        XCTAssertEqual(model.sendTitle, "Slide to send to vote")
    }

    func testASellRowNamesTheExactSharesAndWhatTheyRaise() async {
        let apple = ProposeHoldingTests.holding(name: "Apple", units: "1.2034", tokenAmount: 120_345_678)
        let model = makeSellModel(apple, selling: 60_172_839)

        XCTAssertEqual(model.tradeTitle, "Sell AAPL")
        XCTAssertTrue(model.tradeLine.hasSuffix(" · 0.6017 shares"), model.tradeLine)
        XCTAssertEqual(model.tradeAmount, "$139")
    }

    func testAPreIpoBuyShowsItsLedger() async throws {
        let model = frameModel(kind: .preIpo, amount: 500_000_000)
        XCTAssertEqual(model.preIpoLedger, [])

        model.setPreIpo(try spaceXProfile())

        XCTAssertEqual(
            model.preIpoLedger,
            [
                PreIpoCopy.LedgerLine(label: "Last round · Jun ’26", value: "$165.00"),
                PreIpoCopy.LedgerLine(label: "Pre-IPO estimate · Oct 20", value: "$185.00"),
            ])
    }

    func testThePromptAsksWhyForTheSideBeingProposed() async {
        let apple = ProposeHoldingTests.holding(name: "Apple", units: "1.2034", tokenAmount: 120_345_678)

        XCTAssertEqual(frameModel().thesisPrompt, "Why should we buy this?")
        XCTAssertEqual(makeSellModel(apple, selling: 60_172_839).thesisPrompt, "Why should we sell this?")
    }

    func testEveryProposalShowsTheThesisBox() async {
        XCTAssertTrue(frameModel(kind: .preIpo).showsThesis)
        XCTAssertTrue(frameModel().showsThesis)
    }

    func testARowWithNoQuoteNamesOnlyTheCabal() async {
        let preview = ProposePreview(
            .init(quoteOutAmount: nil, advisoryCode: nil, advisoryMessage: nil, potValueMicros: 0))
        let model = ProposeReviewModel(
            service: ReviewService(), cabalID: "cabal", cabal: .init(name: "A", voters: "B"),
            draft: .buy(symbol: "NVDA", usdcMicros: 1_000_000, thesis: ""), preview: preview,
            trade: .buy(symbol: "NVDA", kind: .stock, tokenDecimals: 8))

        XCTAssertEqual(model.tradeLine, "A")
    }

    func testCabalInfoCountsVotersAndWhatPasses() async {
        var cabal = Components.Schemas.Cabal.sampleWithMembers(role: "member")
        cabal.rules.threshold = "majority"
        XCTAssertEqual(ProposeCabalInfo(cabal).voterCount, 3)
        XCTAssertEqual(ProposeCabalInfo(cabal).neededToPass, 2)
        cabal.rules.threshold = "unanimous"
        XCTAssertEqual(ProposeCabalInfo(cabal).neededToPass, 3)
        XCTAssertEqual(ProposeCabalInfo.shortWindow(seconds: 21_600), "6 hours")
        XCTAssertEqual(ProposeCabalInfo.shortWindow(seconds: 604_800), "7 days")
        XCTAssertEqual(ProposeCabalInfo.shortWindow(seconds: 60), "1 hour")
    }

    func testShortWindowPluralisesAndSwitchesToDays() async throws {
        XCTAssertEqual(ProposeCabalInfo.shortWindow(seconds: 172_800), "2 days")
        XCTAssertEqual(ProposeCabalInfo.shortWindow(seconds: 3_600), "1 hour")
    }

    private func makeSellModel(_ holding: ProposeHolding, selling amount: Decimal) -> ProposeReviewModel {
        let preview = ProposePreview(
            .init(quoteOutAmount: 139_000_000, advisoryCode: nil, advisoryMessage: nil, potValueMicros: 500_000_000))
        return ProposeReviewModel(
            service: ReviewService(), cabalID: "cabal", cabal: .init(name: "Sunday Investors", voters: "All 3 members"),
            draft: .sell(symbol: holding.symbol, tokenAmount: amount, thesis: ""), preview: preview,
            trade: .sell(holding))
    }
}
