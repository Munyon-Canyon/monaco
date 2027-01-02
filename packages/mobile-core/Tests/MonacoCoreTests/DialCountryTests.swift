import XCTest

@testable import MonacoCore

final class DialCountryTests: XCTestCase {
    private func country(_ region: String) throws -> DialCountry {
        try XCTUnwrap(DialCountry.all.first { $0.region == region })
    }

    func testTheTableHasOneValidRowPerRegion() {
        XCTAssertEqual(Set(DialCountry.all.map(\.region)).count, DialCountry.all.count)
        for country in DialCountry.all {
            XCTAssertTrue((1...3).contains(country.code.count) && Int(country.code) != nil, country.region)
            XCTAssertEqual(country.flag.unicodeScalars.count, 2, country.region)
        }
    }

    func testTheListStartsWithTheUnitedStatesAndKeepsEveryCountry() {
        let listed = DialCountry.listed(locale: Locale(identifier: "en_US"))
        XCTAssertEqual(listed.first, .unitedStates)
        XCTAssertEqual(Set(listed), Set(DialCountry.all))
        XCTAssertEqual(DialCountry.unitedStates.flag, "\u{1F1FA}\u{1F1F8}")
    }

    func testALocalNumberGetsTheCountryCodeWithoutItsLeadingZero() throws {
        XCTAssertEqual(DialCountry.unitedStates.number("(555) 123-4567")?.value, "+15551234567")
        XCTAssertEqual(try country("GB").number("07700 900123")?.value, "+447700900123")
        XCTAssertEqual(try country("IT").number("06 1234 5678")?.value, "+390612345678")
        XCTAssertEqual(try country("HU").number("06 20 123 4567")?.value, "+36201234567")
        XCTAssertEqual(try country("RU").number("8 912 345 67 89")?.value, "+79123456789")
        XCTAssertEqual(try country("CI").number("07 08 09 10 11")?.value, "+2250708091011")
        XCTAssertNil(DialCountry.unitedStates.number("555 123"))
    }

    func testAnInternationalNumberWinsOverThePickedCountry() throws {
        XCTAssertEqual(DialCountry.unitedStates.number("+44 7700 900123")?.value, "+447700900123")
        XCTAssertEqual(try country("GB").number("0044 7700 900123")?.value, "+447700900123")
        XCTAssertEqual(try country("GB").following("0049 30").region, "DE")
        XCTAssertEqual(DialCountry.unitedStates.following("+44 7700").region, "GB")
        XCTAssertEqual(DialCountry.unitedStates.following("+353 85").region, "IE")
        XCTAssertEqual(DialCountry.unitedStates.following("555"), .unitedStates)
        XCTAssertEqual(DialCountry.unitedStates.following("+"), .unitedStates)
        XCTAssertEqual(try country("CA").following("+1 416").region, "CA")
    }

    func testPickingACountryReplacesTheCodeThatWasTyped() throws {
        XCTAssertEqual(try country("DE").adopting("+44 7700 900123"), "7700900123")
        XCTAssertEqual(try country("DE").adopting("+49 30 1234"), "+49 30 1234")
        XCTAssertEqual(try country("DE").adopting("030 1234"), "030 1234")
    }
}
