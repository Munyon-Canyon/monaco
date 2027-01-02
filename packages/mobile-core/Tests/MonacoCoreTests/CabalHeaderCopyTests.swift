import MonacoCore
import XCTest

final class CabalHeaderCopyTests: XCTestCase {
    func testWholeDollarsDropsCents() {
        XCTAssertEqual(CabalHeaderCopy.wholeDollars(7_000_000_000), "$7,000")
        XCTAssertEqual(CabalHeaderCopy.wholeDollars(0), "$0")
        XCTAssertEqual(CabalHeaderCopy.wholeDollars(1_234_990_000), "$1,234")
    }

    func testPercentRoundsBasisPointsAndReadsASmallSliceUnderOnePercent() {
        XCTAssertEqual(CabalHeaderCopy.percent(basisPoints: 3500), "35%")
        XCTAssertEqual(CabalHeaderCopy.percent(basisPoints: 0), "0%")
        XCTAssertEqual(CabalHeaderCopy.percent(basisPoints: 40), "<1%")
    }

    func testTheShortNameDropsATrailingCompanyWord() {
        XCTAssertEqual(CabalHeaderCopy.shortName("AC Capital Management"), "AC Capital")
        XCTAssertEqual(CabalHeaderCopy.shortName("Semis or bust"), "Semis or bust")
        XCTAssertEqual(CabalHeaderCopy.shortName("Management"), "Management")
        XCTAssertEqual(CabalHeaderCopy.shortName("Kai Partners Group"), "Kai")
    }

    func testCompactDollarsTrimWholeAmounts() {
        XCTAssertEqual(CabalHeaderCopy.compactDollars(400_000_000), "$400")
        XCTAssertEqual(CabalHeaderCopy.compactDollars(400_500_000), "$400.50")
    }
}
