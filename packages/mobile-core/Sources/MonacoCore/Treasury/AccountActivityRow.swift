import Foundation
import MonacoAPI

public struct AccountActivityRow: Identifiable, Hashable, Sendable {
    public enum Status: Hashable, Sendable {
        case pending
        case settled
        case failed

        public var rowLabel: String? {
            switch self {
            case .pending: "Pending"
            case .settled: nil
            case .failed: "Failed"
            }
        }
    }

    public enum Kind: Hashable, Sendable {
        case deposit
        case withdrawal
        case fund
        case cashOut
    }

    public struct Cabal: Hashable, Sendable {
        public let id: String
        public let name: String
    }

    public let id: String
    public let kind: Kind
    public let title: String
    public let subtitle: String
    public let glyph: String
    public let month: String
    public let day: String
    public let fullDate: String
    public let status: Status
    public let amount: String
    public let isIncoming: Bool
    public let cabal: Cabal?
    public let solscanURL: URL?

    public init(
        _ txn: Components.Schemas.UserTxn, now: Date, timeZone: TimeZone = .current,
        locale: Locale = .autoupdatingCurrent
    ) throws {
        guard let micros = Int64(txn.usdcMicros) else { throw APIError.decoding("usdc_micros") }
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = timeZone
        let cabal = txn.cabal.map { Cabal(id: $0.id, name: $0.name) }
        let sameYear = calendar.component(.year, from: txn.createdAt) == calendar.component(.year, from: now)
        let headline = Self.headline(txn.kind)
        self.id = txn.id
        self.kind = Kind(txn.kind)
        self.glyph = headline.glyph
        self.title = Self.title(
            txn.kind, isSettled: txn.status == .settled, cabalName: cabal?.name ?? "a cabal")
        self.month = Self.string(txn.createdAt, .template("MMM"), calendar, locale)
        self.day = String(calendar.component(.day, from: txn.createdAt))
        let lead = Status(txn.status).rowLabel ?? headline.subtitleLead
        let year = sameYear ? nil : String(calendar.component(.year, from: txn.createdAt))
        self.subtitle = [lead, year].compactMap { $0 }.joined(separator: " · ")
        self.fullDate = Self.string(txn.createdAt, .template("yMMMdjmm"), calendar, locale)
        self.status = Status(txn.status)
        self.amount = UsdAmountFormatter.format(signedMicros: micros)
        self.isIncoming = micros > 0
        self.cabal = cabal
        self.solscanURL = txn.txSignature.flatMap { URL(string: "https://solscan.io/tx/\($0)") }
    }

    public var listAmount: String { amount.hasSuffix(".00") ? String(amount.dropLast(3)) : amount }

    private static func title(
        _ kind: Components.Schemas.UserTxn.KindPayload, isSettled: Bool, cabalName: String
    ) -> String {
        switch kind {
        case .deposit: "Deposit"
        case .withdrawal: "Withdrawal"
        case .fund: isSettled ? "Funded \(cabalName)" : CabalCopy.fundActivityTitle(cabalName: cabalName)
        case .cashOut: isSettled ? "Cashed out of \(cabalName)" : "Cash-out from \(cabalName)"
        }
    }

    private static func headline(
        _ kind: Components.Schemas.UserTxn.KindPayload
    ) -> (glyph: String, subtitleLead: String) {
        switch kind {
        case .deposit: ("arrow.down", "USDC")
        case .withdrawal: ("arrow.up.right", "USDC")
        case .fund: ("person.3", "From cash")
        case .cashOut: ("arrow.down.left", "To cash")
        }
    }

    private static func string(
        _ date: Date, _ pattern: SharedFormatters.DatePattern, _ calendar: Calendar, _ locale: Locale
    ) -> String {
        SharedFormatters.string(from: date, pattern: pattern, locale: locale, calendar: calendar)
    }
}

extension AccountActivityRow.Kind {
    fileprivate init(_ payload: Components.Schemas.UserTxn.KindPayload) {
        switch payload {
        case .deposit: self = .deposit
        case .withdrawal: self = .withdrawal
        case .fund: self = .fund
        case .cashOut: self = .cashOut
        }
    }
}

extension AccountActivityRow.Status {
    fileprivate init(_ payload: Components.Schemas.UserTxn.StatusPayload) {
        switch payload {
        case .pending: self = .pending
        case .settled: self = .settled
        case .failed: self = .failed
        }
    }
}
