import Foundation

extension ProposeReviewModel {
    public var isPreIpoBuy: Bool { !isSell && assetKind == .preIpo }
    public var showsThesis: Bool { true }

    public var thesisPrompt: String { "Why should we \(operation.lowercased()) this?" }

    public var thesisCounter: String? {
        ProposeReasonRules.showsCounter(for: thesis) ? "\(thesis.count) / \(ProposeReasonRules.thesisLimit)" : nil
    }

    public var tradeTitle: String { "\(operation) \(assetName)" }

    public var tradeLine: String {
        if isSell { return "\(cabal.name) · \(heroAmount)" }
        return sharesValue.map { "\(cabal.name) · about \($0) shares" } ?? cabal.name
    }

    public var tradeAmount: String? {
        let micros = isSell ? preview.quoteOutMicros : draft.micros
        return micros.flatMap { $0 > 0 ? PreIpoDates.wholeDollars($0) : nil }
    }

    public var preIpoLedger: [PreIpoCopy.LedgerLine] { preIpo?.ledger ?? [] }

    private var sharesValue: String? {
        quantity(preview).map { ProposalStats.sharesText($0, exact: true) }
    }
}
