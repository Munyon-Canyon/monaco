import MonacoAPI
import MonacoCore
import SwiftUI
import Testing
import UIKit

@testable import Monaco

@MainActor
struct AccountActivityViewTests {
    private static let phone = CGSize(width: 390, height: CGFloat.greatestFiniteMagnitude)
    private static let longCabal = Components.Schemas.UserTxn.CabalPayload(
        id: "cabal-long", name: "The Sunday Investors Club of Greater Metropolitan Lisbon")

    private static func row(
        kind: Components.Schemas.UserTxn.KindPayload, status: Components.Schemas.UserTxn.StatusPayload,
        micros: String, cabal: Components.Schemas.UserTxn.CabalPayload? = nil
    ) throws -> AccountActivityRow {
        let created = Date(timeIntervalSince1970: 1_790_996_400)
        let txn = Components.Schemas.UserTxn(
            id: "\(kind)-\(status)", kind: kind, status: status, usdcMicros: micros, cabal: cabal,
            txSignature: nil, createdAt: created)
        return try AccountActivityRow(
            txn, now: created, timeZone: TimeZone(identifier: "UTC") ?? .current,
            locale: Locale(identifier: "en_US"))
    }

    private static func fitted(_ row: AccountActivityRow, at size: DynamicTypeSize) -> CGSize {
        let view = AccountActivityRowView(row: row, isLast: true)
            .environment(\.dynamicTypeSize, size)
        return UIHostingController(rootView: view).sizeThatFits(in: phone)
    }

    @Test func theSpokenRowCarriesTheStatusTheSignedAmountAndTheFullDate() throws {
        let pending = try Self.row(kind: .withdrawal, status: .pending, micros: "-100000000")
        #expect(
            AccountActivityRowView.spokenLabel(for: pending) == "Withdrawal, Pending, −$100, \(pending.fullDate)")
        let failed = try Self.row(kind: .cashOut, status: .failed, micros: "250500000", cabal: Self.longCabal)
        let spoken = AccountActivityRowView.spokenLabel(for: failed)
        #expect(spoken.hasPrefix("Cash-out from ") && spoken.contains("Failed") && spoken.contains("+$250.50"))
    }

    @Test func twoPendingTransfersCanBeToldApartWithoutOpeningThem() throws {
        let first = try Self.row(kind: .withdrawal, status: .pending, micros: "-100000000")
        let second = try Self.row(kind: .withdrawal, status: .pending, micros: "-2500000000")
        #expect(AccountActivityRowView.spokenLabel(for: first) != AccountActivityRowView.spokenLabel(for: second))
    }

    @Test(arguments: [DynamicTypeSize.large, .xxxLarge, .accessibility3, .accessibility5])
    func aPendingRowWithALongDestinationKeepsItsWidthAtEveryTextSize(size: DynamicTypeSize) throws {
        let row = try Self.row(kind: .fund, status: .pending, micros: "-250000000", cabal: Self.longCabal)
        let fitted = Self.fitted(row, at: size)
        #expect(fitted.width <= Self.phone.width + 1, "row is \(fitted.width)pt wide at \(size)")
        #expect(fitted.height >= MonacoRowLayout.minHeight)
    }

    @Test func theStackedRowIsTallerThanTheInlineRowBecauseTheFiguresDropBelowTheLabels() throws {
        let row = try Self.row(kind: .fund, status: .failed, micros: "-250000000", cabal: Self.longCabal)
        #expect(Self.fitted(row, at: .accessibility5).height > Self.fitted(row, at: .large).height)
    }
}
