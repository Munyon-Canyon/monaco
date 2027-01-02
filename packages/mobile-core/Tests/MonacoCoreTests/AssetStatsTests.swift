import XCTest

@testable import MonacoCore

final class AssetStatsTests: XCTestCase {
    private let nvidia = AssetStats(
        marketCapMicros: "5380000000000000000", volume24hMicros: 9_400_000_000_000, openMicros: 211_170_000,
        yearLowMicros: 86_620_000, yearHighMicros: 224_900_000, heldByCabals: 1)

    func testAboutListsTodayAndSizeAsTheDrawingDoes() {
        XCTAssertEqual(
            nvidia.today(lastCloseMicros: 211_180_000).map { "\($0.label) \($0.value)" },
            ["Opened at $211.17", "Last close $211.18", "Traded today $9.4M"])
        XCTAssertEqual(nvidia.size.map { "\($0.label) \($0.value)" }, ["Market cap $5.38T", "Held by 1 cabal"])
    }

    func testAFactTheServerDoesNotHaveIsLeftOut() {
        let empty = AssetStats(
            marketCapMicros: nil, volume24hMicros: nil, openMicros: nil, yearLowMicros: nil, yearHighMicros: nil,
            heldByCabals: 0)

        XCTAssertEqual(empty.today(lastCloseMicros: nil), [])
        XCTAssertEqual(empty.size, [])
    }

    func testThePriceRangeAlwaysHoldsThePriceItMarks() throws {
        let middle = try XCTUnwrap(AssetPriceRange(lowMicros: 100, highMicros: 300, priceMicros: 150))
        let above = try XCTUnwrap(AssetPriceRange(lowMicros: 100, highMicros: 300, priceMicros: 400))

        XCTAssertEqual(middle.positionBasisPoints, 2_500)
        XCTAssertEqual(above.highMicros, 300)
        XCTAssertEqual(above.positionBasisPoints, 10_000)
        XCTAssertNil(AssetPriceRange(lowMicros: 100, highMicros: 100, priceMicros: 100))
        XCTAssertNil(AssetPriceRange(lowMicros: nil, highMicros: 300, priceMicros: 100))
    }

    func testMarketCapAbbreviatesToTwoDecimalsAndDropsTrailingZeros() {
        XCTAssertEqual(AssetStats.abbreviated("5380000000000000000"), "$5.38T")
        XCTAssertEqual(AssetStats.abbreviated("5000000000000000000"), "$5T")
        XCTAssertEqual(AssetStats.abbreviated("350000000000000000"), "$350B")
        XCTAssertEqual(AssetStats.abbreviated("12340000000000"), "$12.34M")
        XCTAssertEqual(AssetStats.abbreviated("9990000000000000000000"), "$9990T")
        XCTAssertNil(AssetStats.abbreviated("n/a"))
    }

    func testTodayMoveTruncatesToTheCentSoItNeverOverstatesTheMove() throws {
        let move = try XCTUnwrap(AssetTodayMove(priceMicros: 220_000_000, basisPoints: 418))

        XCTAssertEqual(move.changeMicros, 8_820_000)
        XCTAssertEqual(move.line, "+$8.82 · 4.2%")
        XCTAssertFalse(move.isLoss)
    }

    func testTodayMoveForALossHasNoPercentSign() throws {
        let move = try XCTUnwrap(AssetTodayMove(priceMicros: 180_000_000, basisPoints: -80))

        XCTAssertEqual(move.line, "−$1.45 · 0.8%")
        XCTAssertTrue(move.isLoss)
    }

    func testTodayMoveNeedsAPriceAndAChange() {
        XCTAssertNil(AssetTodayMove(priceMicros: nil, basisPoints: 100))
        XCTAssertNil(AssetTodayMove(priceMicros: 100_000_000, basisPoints: nil))
        XCTAssertNil(AssetTodayMove(priceMicros: 100_000_000, basisPoints: -10_000))
    }

    func testAfterHoursMoveReadsAsItsOwnSignedLine() throws {
        let gain = try XCTUnwrap(AssetAfterHoursMove(basisPoints: 20))
        let loss = try XCTUnwrap(AssetAfterHoursMove(basisPoints: -50))

        XCTAssertEqual(gain.line, "After hours +0.2%")
        XCTAssertFalse(gain.isLoss)
        XCTAssertEqual(gain.speech, "after hours up 0.2 percent")
        XCTAssertEqual(loss.line, "After hours −0.5%")
        XCTAssertTrue(loss.isLoss)
        XCTAssertEqual(loss.speech, "after hours down 0.5 percent")
    }

    func testAfterHoursMoveNeedsAChange() {
        XCTAssertNil(AssetAfterHoursMove(basisPoints: nil))
        XCTAssertNil(AssetAfterHoursMove(basisPoints: -10_000))
    }

    func testTheHeaderReadsForVoiceOver() throws {
        let move = try XCTUnwrap(AssetTodayMove(priceMicros: 220_000_000, basisPoints: 418))

        XCTAssertEqual(move.speech(priceMicros: 220_000_000), "220 dollars, up 8 dollars 82, 4.2 percent today")
    }

    func testPositionReturnIsPnlOverCostBasis() {
        let position = AssetCabalPosition(
            cabalID: "c", cabalName: "N", pictureURL: nil, canVote: true, units: "1.0000",
            kind: .stock, valueMicros: 120_000_000, pnlMicros: 20_000_000, costBasisMicros: 100_000_000)
        XCTAssertEqual(position.returnBasisPoints, 2000)
    }

    func testPositionLabelFollowsTheAssetKind() {
        func label(_ kind: AssetKind) -> String {
            AssetCabalPosition(
                cabalID: "c", cabalName: "N", pictureURL: nil, canVote: true, units: "2.5000", kind: kind,
                valueMicros: 0, pnlMicros: 0, costBasisMicros: 0
            ).sharesLabel
        }
        XCTAssertEqual(label(.stock), "2.5 shares")
        XCTAssertEqual(label(.preIpo), "2.5 tokens")
    }
}
