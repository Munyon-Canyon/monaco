import Foundation
import MonacoAPI
import MonacoCore
import XCTest

final class ReceiptContentTests: XCTestCase {
    private static let cabal = Components.Schemas.UserTxn.CabalPayload(id: "cabal-1", name: "Big Ballers")

    func testEachKindNamesItsFromAndToEnds() throws {
        let expected: [(Components.Schemas.UserTxn.KindPayload, String, String)] = [
            (.deposit, "External wallet", "Your cash"),
            (.withdrawal, "Your cash", "External wallet"),
            (.fund, "Your cash", "Big Ballers"),
            (.cashOut, "Big Ballers", "Your cash"),
        ]
        for (kind, from, to) in expected {
            let content = ReceiptContent(try row(kind: kind))
            XCTAssertEqual(value(content, .from), from, "\(kind)")
            XCTAssertEqual(value(content, .to), to, "\(kind)")
        }
    }

    func testOnlyACompletedReceiptSaysTheMoneyArrived() throws {
        let arrived: [(Components.Schemas.UserTxn.KindPayload, String)] = [
            (.deposit, "Landed in your cash"), (.withdrawal, "Sent to your wallet"),
            (.fund, "Added to Big Ballers"), (.cashOut, "Landed in your cash"),
        ]
        for (kind, line) in arrived {
            XCTAssertEqual(ReceiptContent(try row(kind: kind)).eyebrow, line)
            XCTAssertEqual(ReceiptContent(try row(kind: kind, status: .pending)).eyebrow, "On its way")
            XCTAssertEqual(ReceiptContent(try row(kind: kind, status: .failed)).eyebrow, "Didn’t go through")
            XCTAssertEqual(ReceiptContent(try row(kind: kind), status: .unknown).eyebrow, "Checking the status")
        }
    }

    func testTheSharedTextCarriesTheAmountTheFactsAndTheRecord() throws {
        let lines = ReceiptContent(try row(kind: .deposit, signature: "abc")).shareText.split(separator: "\n")
        XCTAssertEqual(lines.prefix(4), ["+$25.00", "Landed in your cash", "From: External wallet", "To: Your cash"])
        XCTAssertEqual(lines.suffix(2), ["Record: txn-1", "https://solscan.io/tx/abc"])
        let pending = ReceiptContent(try row(kind: .deposit, status: .pending, signature: nil)).shareText
        XCTAssertTrue(pending.contains("On its way") && !pending.contains("solscan"))
    }

    func testAnUnfinishedTradeAndAnUnknownStatusUseTheirOwnNotice() {
        XCTAssertEqual(
            ReceiptContent.Status.pending.notice(isPersonal: false)?.message,
            "The vote passed. Execution has not been confirmed.")
        XCTAssertEqual(
            ReceiptContent.Status.unknown.notice(isPersonal: true)?.message,
            "We couldn’t confirm the latest status. This is not proof of failure.")
    }

    func testOnlyAnUnfinishedReceiptCarriesANotice() throws {
        XCTAssertNil(ReceiptContent(try row(kind: .deposit, status: .settled)).notice)
        XCTAssertEqual(
            ReceiptContent(try row(kind: .deposit, status: .pending)).notice?.message,
            "The transfer is processing. The funds are not confirmed at the destination.")
        let failed = ReceiptContent(try row(kind: .deposit, status: .failed)).notice
        XCTAssertEqual(failed?.tone, .negative)
        XCTAssertEqual(
            failed?.message,
            "This operation did not complete. Check the latest record before submitting another request.")
    }

    func testOnlyAFundOrCashOutReceiptOpensItsCabal() throws {
        XCTAssertEqual(ReceiptContent(try row(kind: .fund)).cabal?.id, "cabal-1")
        XCTAssertEqual(ReceiptContent(try row(kind: .cashOut)).cabal?.name, "Big Ballers")
        XCTAssertNil(ReceiptContent(try row(kind: .deposit)).cabal)
        XCTAssertNil(ReceiptContent(try row(kind: .withdrawal)).cabal)
    }

    private func value(_ content: ReceiptContent, _ field: ReceiptContent.Field) -> String? {
        content.keyRows.first { $0.field == field }?.value
    }

    private func row(
        kind: Components.Schemas.UserTxn.KindPayload,
        status: Components.Schemas.UserTxn.StatusPayload = .settled,
        micros: String = "25000000",
        signature: String? = "signature-1"
    ) throws -> AccountActivityRow {
        let created = try XCTUnwrap(SharedFormatters.iso8601Date(from: "2026-10-03T15:00:00Z"))
        let txn = Components.Schemas.UserTxn(
            id: "txn-1", kind: kind, status: status, usdcMicros: micros, cabal: Self.cabal, txSignature: signature,
            createdAt: created)
        return try AccountActivityRow(txn, now: created, locale: Locale(identifier: "en_US_POSIX"))
    }
}
