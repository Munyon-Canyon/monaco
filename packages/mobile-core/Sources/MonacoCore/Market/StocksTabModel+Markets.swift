import Foundation

extension StocksTabModel {
    public nonisolated static let sectionLimit = 5
    nonisolated static let moversRequested = 10

    public var watchlistCount: Int { watchlist?.symbols.count ?? 0 }

    public var watchlistRows: [WatchlistQuotes.Row] { quotes?.rows ?? [] }

    public var stocksPreview: [MarketAsset] {
        Array(stocks.rows.filter { $0.kind != .preIpo }.prefix(Self.sectionLimit))
    }

    public var moverPreview: [MarketAsset] { Array(movers.prefix(Self.sectionLimit)) }

    public func subline(for asset: MarketAsset) -> String {
        MarketFacts.subline(facts[asset.symbol], ticker: asset.ticker)
    }

    public func watchlistChanged() async {
        async let watched: Void = loadMissingQuotes()
        async let known: Void = loadFacts()
        _ = await (watched, known)
    }

    func refreshWatchlist() async {
        async let watched: Void = loadQuotes()
        async let known: Void = loadFacts()
        _ = await (watched, known)
    }

    func loadMovers() async {
        do {
            let list = try await api.read { client in
                try await client.getAssets(query: .init(filter: .movers, limit: Self.moversRequested)).ok.body.json
            }
            movers = MarketMapping.page(list, now: now()).assets
        } catch {
            return
        }
    }

    func loadFacts() async {
        let symbols = Array((watchlist?.symbols ?? []).prefix(WatchlistModel.capacity))
        guard !symbols.isEmpty else {
            facts = [:]
            return
        }
        let joined = symbols.joined(separator: ",")
        do {
            let wire = try await api.read { client in
                try await client.getMyMarketFacts(query: .init(symbols: joined)).ok.body.json
            }
            facts = MarketFacts.map(wire).filter { symbols.contains($0.key) }
        } catch {
            return
        }
    }
}
