import Foundation

public struct ReceiptContent: Equatable, Sendable {
    public enum Mark: Equatable, Sendable {
        case glyph(String)
        case stock(symbol: String, logoURL: URL?)
    }

    public enum Status: Equatable, Sendable {
        case completed
        case pending
        case failed
        case unknown
    }

    public enum Tone: Equatable, Sendable {
        case brand
        case warn
        case negative
    }

    public struct Notice: Equatable, Sendable {
        public let tone: Tone
        public let message: String
    }

    public enum Field: Hashable, Sendable {
        case from
        case to
        case when
    }

    public struct KeyRow: Equatable, Sendable {
        public let field: Field
        public let label: String
        public let value: String
        public let isData: Bool
    }

    public let mark: Mark
    public let eyebrow: String
    public let amount: String
    public let status: Status
    public let isPersonal: Bool
    public let recordID: String
    public let keyRows: [KeyRow]
    public let cabal: AccountActivityRow.Cabal?
    public let proposalID: String?
    public let explorerURL: URL?

    public init(
        mark: Mark, eyebrow: String, amount: String, status: Status, isPersonal: Bool, recordID: String,
        keyRows: [KeyRow],
        cabal: AccountActivityRow.Cabal? = nil, proposalID: String? = nil, explorerURL: URL? = nil
    ) {
        self.mark = mark
        self.eyebrow = eyebrow
        self.amount = amount
        self.status = status
        self.isPersonal = isPersonal
        self.recordID = recordID
        self.keyRows = keyRows
        self.cabal = cabal
        self.proposalID = proposalID
        self.explorerURL = explorerURL
    }

    public init(_ row: AccountActivityRow) {
        self.init(row, status: Status(row.status))
    }

    public init(_ row: AccountActivityRow, status: Status) {
        let ends = Self.ends(row)
        self.init(
            mark: .glyph(row.glyph), eyebrow: Self.outcome(row, status: status), amount: row.amount, status: status,
            isPersonal: true, recordID: row.id,
            keyRows: Self.keyRows(from: ends.from, to: ends.to, when: row.fullDate),
            cabal: row.kind == .fund || row.kind == .cashOut ? row.cabal : nil,
            explorerURL: row.solscanURL)
    }

    public static func keyRows(from: String, to: String, when: String) -> [KeyRow] {
        [
            KeyRow(field: .from, label: "From", value: from, isData: false),
            KeyRow(field: .to, label: "To", value: to, isData: false),
            KeyRow(field: .when, label: "When", value: when, isData: true),
        ]
    }

    private static func outcome(_ row: AccountActivityRow, status: Status) -> String {
        let cabalName = row.cabal?.name ?? "a cabal"
        return switch (row.kind, status) {
        case (.deposit, .completed), (.cashOut, .completed): "Landed in your cash"
        case (.withdrawal, .completed): "Sent to your wallet"
        case (.fund, .completed): "Added to \(cabalName)"
        case (_, .pending): "On its way"
        case (_, .failed): "Didn’t go through"
        case (_, .unknown): "Checking the status"
        }
    }

    private static func ends(_ row: AccountActivityRow) -> (from: String, to: String) {
        let cabalName = row.cabal?.name ?? "a cabal"
        return switch row.kind {
        case .deposit: ("External wallet", "Your cash")
        case .withdrawal: ("Your cash", "External wallet")
        case .fund: ("Your cash", cabalName)
        case .cashOut: (cabalName, "Your cash")
        }
    }

    public var shareText: String {
        let rows = keyRows.map { "\($0.label): \($0.value)" }
        return ([amount, eyebrow] + rows + ["Record: \(recordID)"] + (explorerURL.map { [$0.absoluteString] } ?? []))
            .joined(separator: "\n")
    }

    public var notice: Notice? { status.notice(isPersonal: isPersonal) }
}

extension ReceiptContent.Status {
    init(_ status: AccountActivityRow.Status) {
        switch status {
        case .settled: self = .completed
        case .pending: self = .pending
        case .failed: self = .failed
        }
    }

    public func notice(isPersonal: Bool) -> ReceiptContent.Notice? {
        switch self {
        case .completed:
            nil
        case .pending:
            ReceiptContent.Notice(
                tone: .warn,
                message: isPersonal
                    ? "The transfer is processing. The funds are not confirmed at the destination."
                    : "The vote passed. Execution has not been confirmed.")
        case .failed:
            ReceiptContent.Notice(
                tone: .negative,
                message: "This operation did not complete. Check the latest record before submitting another request.")
        case .unknown:
            ReceiptContent.Notice(
                tone: .warn, message: "We couldn’t confirm the latest status. This is not proof of failure.")
        }
    }
}

#if DEBUG
extension ReceiptContent {
    public static func sampleTrade(status: Status) -> ReceiptContent {
        let eyebrow = status == .completed ? "Bought NVIDIA" : "Buy NVIDIA"
        return ReceiptContent(
            mark: .stock(symbol: "NVDAx", logoURL: nil), eyebrow: eyebrow, amount: "$400.00", status: status,
            isPersonal: false, recordID: "trade-sample-record",
            keyRows: keyRows(
                from: "Big Ballers", to: "Cabal holdings", when: "Oct 3, 2026 at 3:00\u{202F}PM"),
            proposalID: "sample-proposal",
            explorerURL: status == .pending ? nil : URL(string: "https://solscan.io/tx/sample-signature"))
    }
}
#endif
