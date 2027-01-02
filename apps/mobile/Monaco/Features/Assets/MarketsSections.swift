import MonacoCore
import SwiftUI

struct MarketsWatchlistSection: View {
    let model: MonacoCore.StocksTabModel
    let rows: [WatchlistQuotes.Row]
    let open: (MarketAsset) -> Void
    let openSymbol: (String) -> Void
    let manage: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            MonacoSectionHeader(
                "Watchlist", count: model.watchlistCount, trailing: rows.isEmpty ? nil : "Edit",
                actionIdentifier: "markets-watchlist-manage", action: manage
            )
            .secondaryCount()
            .padding(.horizontal, MonacoTheme.Space.gutter)
            if rows.isEmpty {
                MarketsWatchlistEmpty(add: manage)
            } else {
                ForEach(rows) { row in
                    MarketsWatchlistRow(
                        model: model, row: row, isLast: row.id == rows.last?.id, open: open, openSymbol: openSymbol)
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("markets-watchlist")
    }
}

private struct MarketsWatchlistRow: View {
    let model: MonacoCore.StocksTabModel
    let row: WatchlistQuotes.Row
    let isLast: Bool
    let open: (MarketAsset) -> Void
    let openSymbol: (String) -> Void

    var body: some View {
        switch row {
        case .quoted(let asset) where asset.kind == .preIpo:
            MarketsPreIpoRow(
                asset: asset, isLast: isLast, identifier: "markets-watchlist-row-\(asset.symbol)", open: open)
        case .quoted(let asset):
            MarketsWatchRow(
                asset: asset, subline: model.subline(for: asset), isLast: isLast,
                identifier: "markets-watchlist-row-\(asset.symbol)", open: open)
        case .loading:
            StockRowSkeleton(rows: 1)
        case .unavailable(let symbol):
            Button {
                openSymbol(symbol)
            } label: {
                MarketsRowFrame(isLast: isLast) {
                    StockMark(symbol: symbol, size: MarketsRowMetrics.logo)
                } labels: {
                    Text(AssetSymbolFormatter.display(symbol, kind: .stock))
                        .font(MonacoTheme.Typo.rowTitle)
                        .foregroundStyle(MonacoTheme.primaryText)
                } trailing: {
                    Text("—").font(MonacoTheme.Typo.headline).foregroundStyle(MonacoTheme.secondaryText)
                }
            }
            .buttonStyle(.monacoRow)
            .accessibilityIdentifier("markets-watchlist-row-\(symbol)")
        }
    }
}

struct MarketsStocksSection: View {
    let rows: [MarketAsset]
    let open: (MarketAsset) -> Void
    let onLastAppear: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            MonacoSectionHeader("All stocks").padding(.horizontal, MonacoTheme.Space.gutter)
            LazyVStack(spacing: 0) {
                ForEach(rows) { asset in
                    row(asset, isLast: asset.id == rows.last?.id)
                        .onAppear { if asset.id == rows.last?.id { onLastAppear() } }
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("markets-stocks")
    }

    @ViewBuilder private func row(_ asset: MarketAsset, isLast: Bool) -> some View {
        let identifier = "markets-stocks-row-\(asset.symbol)"
        if asset.kind == .preIpo {
            MarketsPreIpoRow(asset: asset, isLast: isLast, identifier: identifier, open: open)
        } else {
            MarketsWatchRow(asset: asset, subline: asset.ticker, isLast: isLast, identifier: identifier, open: open)
        }
    }
}

struct MarketsPreIpoSection: View {
    let rows: [MarketAsset]
    let open: (MarketAsset) -> Void
    let info: () -> Void
    let onLastAppear: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            MonacoSectionHeader(MarketsInfoCopy.preIpoTitle)
                .info(identifier: "markets-preipo-info", action: info)
                .padding(.horizontal, MonacoTheme.Space.gutter)
            LazyVStack(spacing: 0) {
                ForEach(rows) { asset in
                    MarketsPreIpoRow(
                        asset: asset, isLast: asset.id == rows.last?.id,
                        identifier: "markets-preipo-row-\(asset.symbol)", open: open
                    )
                    .onAppear { if asset.id == rows.last?.id { onLastAppear() } }
                }
            }
            if let footer = PreIpoRowCopy.footer(asOfDates: rows.compactMap { $0.estimate?.asOf }) {
                Text(footer)
                    .font(MonacoTheme.Typo.caption)
                    .foregroundStyle(MonacoTheme.secondaryText)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                    .padding(.top, MonacoTheme.Space.sm)
                    .accessibilityIdentifier("markets-preipo-footer")
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("markets-preipo")
    }
}

struct MarketsPreIpoInfoSheet: View {
    var body: some View {
        Text(MarketsInfoCopy.preIpo)
            .font(MonacoTheme.Typo.subhead)
            .foregroundStyle(MonacoTheme.secondaryText)
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .padding(.bottom, MonacoTheme.Space.m)
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityIdentifier("markets-preipo-info-body")
            .monacoFittedSheet(title: MarketsInfoCopy.preIpoTitle, showsClose: true)
    }
}

struct MarketsWatchlistEmpty: View {
    let add: () -> Void

    var body: some View {
        HStack(spacing: MonacoTheme.Space.sm) {
            SunkenGlyphMark(systemImage: "star", size: 36)
            VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
                Text("Your market, at a glance")
                    .font(MonacoTheme.Typo.captionStrong)
                    .foregroundStyle(MonacoTheme.primaryText)
                Text("Star a stock to watch it here.")
                    .font(MonacoTheme.Typo.caption)
                    .foregroundStyle(MonacoTheme.secondaryText)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            Button("Add", action: add)
                .buttonStyle(.monacoCompact)
                .accessibilityIdentifier("markets-watchlist-add")
        }
        .padding(MonacoTheme.Space.sm)
        .overlay(
            RoundedRectangle(cornerRadius: MonacoTheme.Radius.cardTight, style: .continuous)
                .strokeBorder(MonacoTheme.border, lineWidth: 1)
        )
        .padding(.horizontal, MonacoTheme.Space.gutter)
    }
}

struct MarketsLoading: View {
    private static let tileHeight: CGFloat = 146

    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.section) {
            ForEach(0..<2, id: \.self) { _ in
                SkeletonFraction(0.4) { SkeletonBar() }.padding(.top, MonacoTheme.Space.s)
                HStack(spacing: MonacoTheme.Space.s) {
                    ForEach(0..<3, id: \.self) { _ in
                        SkeletonBlock(height: Self.tileHeight, radius: MonacoTheme.Radius.card)
                    }
                }
            }
            MonacoRowSkeleton(rows: 4, markShape: .squircle(size: MarketsRowMetrics.logo))
                .monacoBleed()
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .accessibilityHidden(true)
    }
}
