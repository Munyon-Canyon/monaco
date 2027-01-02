#if DEBUG
import MonacoAPI
import MonacoCore
import SwiftUI

enum StocksTabSampleScenario: String, CaseIterable {
    case ready
    case watchlistEmpty
    case watchlist, preIpo
    case noResults
    case search
    case loading
    case results
    case resultsPeople
    case resultsCabals
    case failed
    case empty
    case paused
    case held
    case movers
    case listMovers

    static let launchArgument = "-MonacoStocksTabSample"

    var script: SampleAPIScript {
        var script = SampleAPIScript(catalog: MarketsSampleCatalog.marketsAssets)
        switch self {
        case .ready, .watchlistEmpty, .watchlist, .preIpo: break
        case .results, .resultsPeople, .resultsCabals: script.showResults()
        case .held: script.held = .sampleAndres
        case .search: script = SampleAPIScript(catalog: MarketsSampleCatalog.searchAssets)
        case .loading: script.mode = .hang
        case .failed: script.mode = .assetsUnavailable
        case .empty: script.mode = .empty
        case .paused: script = SampleAPIScript(includesPausedStock: true)
        case .noResults: script = SampleAPIScript(catalog: MoversSample.movers)
        case .movers, .listMovers: script = SampleAPIScript(catalog: MoversSample.catalog)
        }
        return script
    }

    var watched: [String] {
        switch self {
        case .ready, .movers, .watchlist: MarketsSampleCatalog.marketsWatched
        default: []
        }
    }

    var query: String {
        switch self {
        case .noResults: "spacex"
        case .results, .resultsPeople, .resultsCabals: "NVDA"
        case .search: "micro"
        default: ""
        }
    }

    var browse: MonacoCore.StocksTabModel.Browse {
        switch self {
        case .held: .held
        case .watchlist, .watchlistEmpty: .watchlist
        case .preIpo: .preIpo
        default: .all
        }
    }

    var routes: [any AppRoute] {
        self == .listMovers ? [MarketsListRoute(order: .movers)] : []
    }

    var searchTab: MarketsSearchTab {
        switch self {
        case .resultsPeople: .people
        case .resultsCabals: .cabals
        default: .top
        }
    }
}

enum MoversSample {
    static let movers: [Components.Schemas.AssetSummary] = [
        mover("AMDx", "AMD xStock", 178_400_000, 790),
        mover("NFLXx", "Netflix xStock", 1_180_000_000, 520),
        mover("TSLAx", "Tesla xStock", 262_500_000, -240),
        mover("AMZNx", "Amazon xStock", 205_000_000, -210),
        mover("MSFTx", "Microsoft xStock", 350_000_000, 160),
    ]

    static let catalog =
        movers + MarketsSampleCatalog.marketsAssets.filter { asset in !movers.contains { $0.symbol == asset.symbol } }

    private static func mover(
        _ symbol: String, _ name: String, _ priceMicros: Int64, _ changeBps: Int32
    ) -> Components.Schemas.AssetSummary {
        let step = priceMicros / 200
        let slope: Int64 = changeBps < 0 ? -1 : 1
        let wobble: [Int64] = [0, 3, 1, 4, 2, 5, 4, 7, 6, 9, 8, 11]
        return Components.Schemas.AssetSummary(
            id: "01890a5d-ac96-774b-bcce-b302099a8070",
            symbol: symbol, displayName: name, issuer: .xstocks, kind: .equity, logoUrl: nil,
            priceMicros: priceMicros, priceAsOf: Date(), changeBps: changeBps,
            sparklineMicros: wobble.map { priceMicros - slope * (11 - $0) * step }, quotable: true,
            session: .open, tradable: true)
    }
}

extension SampleAPIScript {
    fileprivate mutating func showResults() {
        foundPeople = [
            .init(
                userId: "01890a5d-ac96-774b-bcce-b302099a8101", handle: "priya", displayName: "Priya", photoUrl: nil,
                followedByMe: false),
            .init(
                userId: "01890a5d-ac96-774b-bcce-b302099a8102", handle: "nora.v", displayName: "Nora", photoUrl: nil,
                followedByMe: false),
        ]
        foundCabals = [
            .init(
                id: "01890a5d-ac96-774b-bcce-b302099a8059", name: "AC Capital", pictureUrl: nil, memberCount: 8,
                joinMode: "request", isMember: true, myAccessRequestStatus: nil)
        ]
        foundPosts = [
            .samplePost(
                60, by: "Priya", in: "AC Capital", hoursAgo: 2, replies: 6,
                body: "Earnings next week. I want more before, and we can add on a dip.")
        ]
    }
}

final class StocksTabSampleHarnessEntry: SampleHarnessEntry {
    @MainActor
    override class func root(arguments: [String], auth: PrivyAuthService) -> AnyView? {
        return scenarioRoot(
            StocksTabSampleScenario.self, flag: StocksTabSampleScenario.launchArgument, arguments: arguments
        ) { scenario in
            SampleAPIProtocol.install(scenario.script)
            MarketsSampleCatalog.install(watched: scenario.watched)
            StocksTab.sampleQuery = scenario.query
            StocksTabView.sampleBrowse = scenario.browse
            MarketsSearchTab.initial = scenario.searchTab
            return AnyView(SampleAppFrame(auth: auth, tab: .stocks, routes: scenario.routes))
        }
    }
}
#endif
