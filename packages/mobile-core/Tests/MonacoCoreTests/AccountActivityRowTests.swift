import Foundation
import MonacoAPI
import MonacoCore
import XCTest

final class AccountActivityRowTests: XCTestCase {
    private static let now = "2026-10-04T12:00:00Z"
    private static let sundayInvestors = Components.Schemas.UserTxn.CabalPayload(
        id: "cabal-1", name: "Sunday Investors")

    func testEachKindGetsItsTitleAndGlyph() throws {
        let expected: [(Components.Schemas.UserTxn.KindPayload, String, String)] = [
            (.deposit, "Deposit", "arrow.down"),
            (.withdrawal, "Withdrawal", "arrow.up.right"),
            (.fund, "Funded Sunday Investors", "person.3"),
            (.cashOut, "Cashed out of Sunday Investors", "arrow.down.left"),
        ]
        for (kind, title, glyph) in expected {
            let row = try makeRow(kind: kind, cabal: Self.sundayInvestors)
            XCTAssertEqual(row.title, title, "\(kind)")
            XCTAssertEqual(row.glyph, glyph, "\(kind)")
        }
    }

    func testAnUnfinishedMoveNeverClaimsTheMoneyMoved() throws {
        let unfinished: [Components.Schemas.UserTxn.StatusPayload] = [.pending, .failed]
        for status in unfinished {
            let fund = try makeRow(kind: .fund, status: status, cabal: Self.sundayInvestors)
            let cashOut = try makeRow(kind: .cashOut, status: status, cabal: Self.sundayInvestors)
            XCTAssertEqual(fund.title, "Funding Sunday Investors", "\(status)")
            XCTAssertEqual(cashOut.title, "Cash-out from Sunday Investors", "\(status)")
        }
    }

    func testTheSubtitleSaysWhereTheMoneyIsOrWhyItIsNot() throws {
        XCTAssertEqual(try makeRow(kind: .deposit).subtitle, "USDC")
        XCTAssertEqual(try makeRow(kind: .fund, cabal: Self.sundayInvestors).subtitle, "From cash")
        XCTAssertEqual(try makeRow(kind: .cashOut, cabal: Self.sundayInvestors).subtitle, "To cash")
        XCTAssertEqual(try makeRow(kind: .withdrawal, status: .pending).subtitle, "Pending")
        XCTAssertEqual(try makeRow(kind: .withdrawal, status: .failed).subtitle, "Failed")
    }

    func testTheDateColumnFollowsTheDeviceTimeZoneAndAnOlderYearIsNamed() throws {
        let row = try makeRow(at: "2026-10-03T15:00:00Z")
        XCTAssertEqual([row.month, row.day, row.subtitle], ["Oct", "3", "USDC"])
        let central = try makeRow(at: "2026-01-01T02:00:00Z", timeZone: try Self.zone(hours: -5))
        XCTAssertEqual([central.month, central.day, central.subtitle], ["Dec", "31", "USDC · 2025"])
    }

    func testTheListDropsCentsOnlyWhenTheyAreZero() throws {
        XCTAssertEqual(try makeRow(micros: "100000000").listAmount, "+$100")
        XCTAssertEqual(try makeRow(micros: "-250500000").listAmount, "\u{2212}$250.50")
    }

    func testAFundOrCashOutWithoutACabalSaysACabal() throws {
        XCTAssertEqual(try makeRow(kind: .fund, cabal: nil).title, "Funded a cabal")
        XCTAssertEqual(try makeRow(kind: .cashOut, cabal: nil).title, "Cashed out of a cabal")
    }

    func testTheReceiptGetsTheCabalOnlyWhenThereIsOne() throws {
        let withCabal = try makeRow(kind: .fund, cabal: Self.sundayInvestors)
        XCTAssertEqual(withCabal.cabal?.id, "cabal-1")
        XCTAssertEqual(withCabal.cabal?.name, "Sunday Investors")
        XCTAssertNil(try makeRow(kind: .deposit, cabal: nil).cabal)
    }

    func testOnlyAPendingOrFailedRowNamesItsStatusInTheList() throws {
        let pending = try makeRow(status: .pending)
        let settled = try makeRow(status: .settled)
        let failed = try makeRow(status: .failed)

        XCTAssertEqual([pending.status, settled.status, failed.status], [.pending, .settled, .failed])
        XCTAssertEqual(pending.status.rowLabel, "Pending")
        XCTAssertNil(settled.status.rowLabel)
        XCTAssertEqual(failed.status.rowLabel, "Failed")
    }

    func testAmountsCarryTheirSignAndATypographicMinus() throws {
        XCTAssertEqual(try makeRow(micros: "25000000").amount, "+$25.00")
        XCTAssertEqual(try makeRow(micros: "-500000000").amount, "\u{2212}$500.00")
        XCTAssertEqual(try makeRow(micros: "-1234560000").amount, "\u{2212}$1,234.56")
        XCTAssertEqual(try makeRow(micros: "0").amount, "$0.00")
    }

    func testAnAmountThatIsNotAnIntegerFailsTheRowInsteadOfShowingZero() {
        for micros in ["", "abc", "1.5", "99999999999999999999"] {
            XCTAssertThrowsError(try makeRow(micros: micros), micros) { error in
                XCTAssertEqual(error as? APIError, .decoding("usdc_micros"))
            }
        }
    }

    func testTheFullDateAlwaysHasTheYearAndTheTime() throws {
        XCTAssertEqual(try makeRow(at: "2026-10-03T15:00:00Z").fullDate, "Oct 3, 2026 at 3:00\u{202F}PM")
        XCTAssertEqual(try makeRow(at: "2025-10-03T15:00:00Z").fullDate, "Oct 3, 2025 at 3:00\u{202F}PM")
    }

    func testTheTimeFollowsA24HourLocale() throws {
        let gb = Locale(identifier: "en_GB")
        XCTAssertEqual(try makeRow(at: "2026-10-03T15:05:00Z", locale: gb).fullDate, "3 Oct 2026 at 15:05")
    }

    func testSolscanLinksTheTransactionOnlyOnceItWasSent() throws {
        XCTAssertEqual(try makeRow(signature: "abc123").solscanURL, URL(string: "https://solscan.io/tx/abc123"))
        XCTAssertNil(try makeRow(signature: nil).solscanURL)
    }

    @MainActor
    func testThePendingFilterKeepsOnlyPendingRowsAndAllShowsEveryRow() async {
        let model = AccountActivityModel.preview(.pending, clock: { Date(timeIntervalSince1970: 1_790_996_400) })
        await model.load()

        XCTAssertEqual(model.filter, .all, "All is the default")
        XCTAssertEqual(model.visibleRows.count, 3)
        model.filter = .pending
        XCTAssertEqual(model.visibleRows.map(\.title), ["Withdrawal"])
        XCTAssertFalse(model.isFilterEmpty)
    }

    @MainActor
    func testInAndOutSplitTheHistoryByTheSignOfTheAmount() async {
        let model = AccountActivityModel.preview(.full, clock: { Date(timeIntervalSince1970: 1_790_996_400) })
        await model.load()
        let all = model.rows.count
        model.filter = .incoming
        let incoming = model.visibleRows
        model.filter = .outgoing
        let outgoing = model.visibleRows

        XCTAssertTrue(!incoming.isEmpty && incoming.allSatisfy { $0.amount.hasPrefix("+") })
        XCTAssertTrue(!outgoing.isEmpty && outgoing.allSatisfy { $0.amount.hasPrefix("\u{2212}") })
        XCTAssertEqual(incoming.count + outgoing.count, all)
    }

    @MainActor
    func testThePendingFilterSaysNoneOnlyOnceTheHistoryIsExhausted() async {
        let model = AccountActivityModel.preview(.ready, clock: { Date(timeIntervalSince1970: 1_790_996_400) })
        await model.load()
        model.filter = .pending
        await model.fillFilter()

        XCTAssertTrue(model.visibleRows.isEmpty)
        XCTAssertTrue(model.isFilterEmpty)
    }

    @MainActor
    func testThePendingFilterKeepsLoadingPagesUntilARowMatches() async {
        let model = AccountActivityModel.preview(.full, clock: { Date(timeIntervalSince1970: 1_790_996_400) })
        await model.load()
        model.filter = .pending
        await model.fillFilter()

        XCTAssertFalse(model.visibleRows.isEmpty)
        XCTAssertTrue(model.visibleRows.allSatisfy { $0.status == .pending })
    }

    func testTheSamplePagesMapToTheRowsTheQAScriptExpects() throws {
        let zone = try Self.zone(hours: 0)
        let now = try Self.date(Self.now)
        let first = try Components.Schemas.UserTxnPage.sampleFirst.items.map {
            try AccountActivityRow($0, now: now, timeZone: zone, locale: Locale(identifier: "en_US_POSIX"))
        }
        let second = try Components.Schemas.UserTxnPage.sampleSecond.items.map {
            try AccountActivityRow($0, now: now, timeZone: zone, locale: Locale(identifier: "en_US_POSIX"))
        }

        XCTAssertEqual(first.prefix(3).map(\.title), ["Deposit", "Funded QA pot", "Withdrawal"])
        XCTAssertEqual(first.prefix(3).map(\.amount), ["+$25.00", "\u{2212}$10.00", "\u{2212}$5.00"])
        XCTAssertEqual(first[2].status, .pending)
        XCTAssertTrue(second.contains { $0.subtitle.hasSuffix(" · 2025") })
        XCTAssertEqual(Set((first + second).map(\.id)).count, first.count + second.count)
        XCTAssertNotNil(Components.Schemas.UserTxnPage.sampleFirst.nextCursor)
        XCTAssertNil(Components.Schemas.UserTxnPage.sampleSecond.nextCursor)
        XCTAssertTrue(Components.Schemas.UserTxnPage.sampleEmpty.items.isEmpty)
    }

    private func makeRow(
        kind: Components.Schemas.UserTxn.KindPayload = .deposit,
        status: Components.Schemas.UserTxn.StatusPayload = .settled,
        micros: String = "25000000",
        cabal: Components.Schemas.UserTxn.CabalPayload? = nil,
        signature: String? = "signature-1",
        at created: String = "2026-10-03T15:00:00Z",
        timeZone: TimeZone? = nil,
        locale: Locale = Locale(identifier: "en_US_POSIX")
    ) throws -> AccountActivityRow {
        let txn = Components.Schemas.UserTxn(
            id: "txn-1", kind: kind, status: status, usdcMicros: micros, cabal: cabal, txSignature: signature,
            createdAt: try Self.date(created))
        return try AccountActivityRow(
            txn, now: try Self.date(Self.now), timeZone: try timeZone ?? Self.zone(hours: 0),
            locale: locale)
    }

    private static func date(_ iso: String) throws -> Date {
        try XCTUnwrap(SharedFormatters.iso8601Date(from: iso))
    }

    private static func zone(hours: Int) throws -> TimeZone {
        try XCTUnwrap(TimeZone(secondsFromGMT: hours * 3600))
    }
}
