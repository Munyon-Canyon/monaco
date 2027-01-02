import MonacoCore
import SwiftUI

struct ReceiptView: View {
    enum Phase {
        case loading
        case loaded(ReceiptContent)
        case failed
    }

    let phase: Phase
    var openProposal: (String) -> Void = { _ in }
    var reload: () -> Void = {}

    init(
        _ content: ReceiptContent, openProposal: @escaping (String) -> Void = { _ in }
    ) {
        phase = .loaded(content)
        self.openProposal = openProposal
    }

    init(phase: Phase, reload: @escaping () -> Void) {
        self.phase = phase
        self.reload = reload
    }

    var body: some View {
        Group {
            switch phase {
            case .loading:
                ReceiptSkeleton()
            case .failed:
                ScrollView {
                    MoneyLoadFailure(identifier: "account-txn-receipt-error", retry: reload)
                }
            case .loaded(let content):
                ScrollView {
                    ReceiptBody(content: content, openProposal: openProposal)
                }
            }
        }
        .monacoCanvas()
        .navigationBarTitleDisplayMode(.inline)
    }
}

private enum ReceiptMetrics {
    static let heroMark: CGFloat = 44
    static let skeletonBarWidth: CGFloat = 160
    static let heroPadding: CGFloat = 26
}

private struct ReceiptSkeleton: View {
    var body: some View {
        VStack(spacing: MonacoTheme.Space.m) {
            SkeletonBlock(
                width: ReceiptMetrics.heroMark, height: ReceiptMetrics.heroMark, radius: ReceiptMetrics.heroMark / 2)
            SkeletonBar(width: ReceiptMetrics.skeletonBarWidth)
            SkeletonBar(width: ReceiptMetrics.skeletonBarWidth)
            SkeletonCardBlock()
            Spacer(minLength: 0)
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .padding(.top, MonacoTheme.Space.l)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Loading transaction")
    }
}

private struct ReceiptBody: View {
    let content: ReceiptContent
    let openProposal: (String) -> Void

    @Environment(ToastCenter.self) private var toasts

    var body: some View {
        VStack(spacing: 0) {
            hero
            if let notice = content.notice {
                MonacoNotice(Self.tone(notice.tone), message: notice.message)
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                    .padding(.bottom, MonacoTheme.Space.m)
            }
            MonacoCard(style: .inset) {
                MonacoKeyRows { keyRows }
            }
            .padding(.horizontal, MonacoTheme.Space.gutter)
            ShareLink(item: content.shareText) {
                Label("Share receipt", systemImage: MonacoIcon.share.symbol)
            }
            .buttonStyle(.monacoSecondary)
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .padding(.top, MonacoTheme.Space.m)
            .accessibilityIdentifier("account-txn-receipt-share")
            links
                .padding(.top, MonacoTheme.Space.s)
        }
        .padding(.bottom, MonacoTheme.Space.l)
    }

    private var hero: some View {
        VStack(spacing: MonacoTheme.Space.s) {
            mark
                .accessibilityHidden(true)
            amount
                .lineLimit(1)
                .minimumScaleFactor(MoneyStyle.amount.minimumScaleFactor)
                .accessibilityElement(children: .ignore)
                .accessibilityLabel(content.amount)
                .accessibilityIdentifier("account-txn-receipt-amount")
            Text(content.eyebrow)
                .font(MonacoTheme.Typo.subhead)
                .foregroundStyle(MonacoTheme.secondaryText)
                .multilineTextAlignment(.center)
                .monacoPrivate()
                .accessibilityIdentifier("account-txn-receipt-status")
        }
        .frame(maxWidth: .infinity)
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .padding(.vertical, ReceiptMetrics.heroPadding)
        .accessibilityElement(children: .contain)
    }

    private var amount: some View {
        let cents = content.amount.firstMatch(of: /\.\d{2}$/).map { String($0.output) } ?? ""
        return HStack(alignment: .firstTextBaseline, spacing: 0) {
            Text(content.amount.dropLast(cents.count)).moneyFigure(.amount).foregroundStyle(MonacoTheme.ink)
            Text(cents).moneyFigure(.amount, scale: 0.56).foregroundStyle(MonacoTheme.secondaryText)
        }
    }

    @ViewBuilder private var mark: some View {
        switch content.mark {
        case .glyph(let symbol):
            MonacoDome(
                size: ReceiptMetrics.heroMark, isGo: content.status == .completed, isStop: content.status == .failed
            ) {
                Image(systemName: symbol).font(MonacoTheme.Typo.headline)
            }
        case .stock(let symbol, let logoURL):
            StockMark(symbol: symbol, size: .receipt, logoURL: logoURL)
        }
    }

    @ViewBuilder private var keyRows: some View {
        let rows = content.keyRows
        ForEach(Array(rows.enumerated()), id: \.element.field) { index, row in
            keyRow(row, isLast: index == rows.count - 1 && content.cabal == nil)
        }
        if let cabal = content.cabal {
            NavigationLink(value: AnyAppRoute(CabalRoute(id: cabal.id))) {
                ReceiptLine(label: "Cabal", value: .words(cabal.name), isLast: true)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.monacoRow)
            .accessibilityIdentifier("account-txn-receipt-cabal")
        }
    }

    @ViewBuilder
    private func keyRow(_ row: ReceiptContent.KeyRow, isLast: Bool) -> some View {
        switch row.field {
        case .when:
            ReceiptLine(label: row.label, value: .data(row.value), isLast: isLast)
                .accessibilityIdentifier("account-txn-receipt-time")
        case .from, .to:
            ReceiptLine(label: row.label, value: .words(row.value), isLast: isLast)
        }
    }

    private var links: some View {
        VStack(spacing: 0) {
            if let id = content.proposalID {
                Button("Original proposal") { openProposal(id) }
                    .accessibilityIdentifier("receipt-original-proposal")
            }
            if let url = content.explorerURL {
                Link("View on explorer", destination: url)
                    .accessibilityHint("Opens Safari")
                    .accessibilityIdentifier("account-txn-receipt-solscan")
            }
            Button("Copy record ID") {
                UIPasteboard.general.string = content.recordID
                toasts.show(success: "Record ID copied.")
            }
            .accessibilityIdentifier("account-txn-receipt-copy-id")
        }
        .buttonStyle(.monacoText)
    }

    private static func tone(_ tone: ReceiptContent.Tone) -> MonacoNotice.Tone {
        switch tone {
        case .brand: .info
        case .warn: .warn
        case .negative: .error
        }
    }
}
