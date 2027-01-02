#if DEBUG
import MonacoAPI
import MonacoCore
import SwiftUI

enum AssetDetailSampleScenario: String, CaseIterable {
    case open
    case manyClosed
    case loss
    case statsDashes
    case statsInfo
    case candlesSparse
    case candlesLong
    case noHolders
    case noProposals
    case preMarket
    case afterHours
    case closed
    case preIpo
    case preIpoNoProfile
    case untradable
    case paused
    case about
    case aboutSparse
    case discussionEmpty
    case emptyChart
    case chartFailed
    case loading
    case failed

    static let launchArgument = "-MonacoAssetDetailSample"

    var script: SampleAPIScript {
        var script = SampleAPIScript()
        switch self {
        case .open, .about, .noProposals, .discussionEmpty, .statsInfo: script.show(.nvda)
        case .manyClosed: script.show(.nvda)
        case .loss: script.makeLoss()
        case .statsDashes, .aboutSparse: script.show(.nvdaDashes)
        case .candlesSparse: script.sparseCandles = true
        case .candlesLong: script.candleCount = 2_200
        case .noHolders: script.cabalCount = 0
        case .preMarket: script.asset.session = .preMarket
        case .afterHours: script.asset.session = .afterHours
        case .closed:
            script.asset.session = .init(
                state: .closed, continuous: false, holiday: "Thanksgiving Day", earlyClose: false)
        case .preIpo:
            script.show(.spaceX)
            script.showPreIpoInYourCabals()
        case .preIpoNoProfile:
            var noProfile = Components.Schemas.AssetDetail.spaceX
            noProfile.preIpo = nil
            script.show(noProfile)
            script.showPreIpoInYourCabals()
        case .untradable: script.asset.tradable = false
        case .paused: script.asset = .paused
        case .emptyChart: script.chart = .empty
        case .chartFailed: script.mode = .chartUnavailable
        case .loading: script.mode = .hang
        case .failed: script.mode = .assetsUnavailable
        }
        if [.open, .about, .discussionEmpty].contains(self) { script.makeFrameNVIDIA() }
        script.asset.priceAsOf = Date()
        script.assets[script.asset.symbol]?.priceAsOf = script.asset.priceAsOf
        if [.open, .about, .manyClosed].contains(self) {
            script.showInYourCabals(closedFirst: self == .manyClosed)
            script.showDiscussion()
        }
        if self == .discussionEmpty { script.held = .sampleAndres }
        return script
    }
}

extension Components.Schemas.FeedItem {
    static func samplePost(
        _ number: Int, by name: String, in cabal: String, hoursAgo: Double, replies: Int32, body: String
    ) -> Self {
        var item = sampleProposalPost(
            number: number, cabalID: "01890a5d-ac96-774b-bcce-b302099a8059", cabalName: cabal, symbol: "NVDAx",
            usdcMicros: 400_000_000, open: true, minutesAgo: hoursAgo * 60)
        item.actorId = "sample-\(name.lowercased())"
        item.actorName = name
        item.body = body
        item.replyCount = replies
        return item
    }

    static func sampleFill(_ number: Int, by name: String, at filledAt: Date) -> Self {
        var item = samplePost(number, by: name, in: "AC Capital", hoursAgo: 3, replies: 0, body: "")
        item.kind = "result"
        item.status = "executed"
        item.caller = .init(id: "sample-\(name.lowercased())", name: name, photoUrl: nil)
        item.filledAt = filledAt
        return item
    }
}

extension SampleAPIScript {
    fileprivate mutating func showDiscussion() {
        var posts: [Components.Schemas.FeedItem] = [
            .samplePost(
                50, by: "Priya", in: "AC Capital", hoursAgo: 2, replies: 6,
                body: "Data centers can\u{2019}t buy enough of these."),
            .samplePost(
                51, by: "Nora", in: "Tech Titans", hoursAgo: 5, replies: 12, body: "Great company, silly price."),
        ]
        for index in posts.indices { posts[index].status = "passed" }
        assetFeed += posts
        guard let first = chart.points.first?.t, let last = chart.points.last?.t else { return }
        let span = last.timeIntervalSince(first)
        assetFeed += zip(["Kai", "Mia", "Rex"], [0.3, 0.52, 0.78]).enumerated().map { index, fill in
            .sampleFill(52 + index, by: fill.0, at: first.addingTimeInterval(span * fill.1))
        }
    }

    fileprivate mutating func showInYourCabals(closedFirst: Bool) {
        held = .sampleAndres
        let cabalID = "01890a5d-ac96-774b-bcce-b302099a8059"
        func post(_ number: Int, open: Bool, minutesAgo: Double) -> Components.Schemas.FeedItem {
            .sampleProposalPost(
                number: number, cabalID: cabalID, cabalName: "AC Capital", symbol: "NVDAx", usdcMicros: 400_000_000,
                open: open, minutesAgo: minutesAgo)
        }
        assetFeed = [post(30, open: true, minutesAgo: closedFirst ? 60 * 24 * 9 : 8)]
        if closedFirst { assetFeed += (31...35).map { post($0, open: false, minutesAgo: Double($0 - 30) * 90) } }
    }

    fileprivate mutating func showPreIpoInYourCabals() {
        held = .sampleAndres
        var post = Components.Schemas.FeedItem.sampleProposalPost(
            number: 40, cabalID: "01890a5d-ac96-774b-bcce-b302099a8062", cabalName: "Tech Titans",
            symbol: "tSpaceX", usdcMicros: 500_000_000, open: true, minutesAgo: 8)
        post.tally = .init(yes: 2, no: 0, voters: 6, needed: 4)
        post.commentCount = 3
        post.expiresAt = Date(timeIntervalSinceNow: 20 * 3600 + 600)
        assetFeed = [post]
    }

    mutating func show(_ detail: Components.Schemas.AssetDetail) {
        asset = detail
        assets[detail.symbol] = detail
    }

    fileprivate mutating func makeFrameNVIDIA() {
        let start: Int64 = 211_170_000
        let end: Int64 = 220_000_000
        asset.priceMicros = end
        asset.changeBps = 418
        assets[asset.symbol]?.priceMicros = end
        assets[asset.symbol]?.changeBps = 418
        let lastBar: Int64 = 1_790_085_300
        let swings: [Int64] = [
            0, 1_200_000, 2_000_000, 600_000, -500_000, 300_000, 1_500_000, 2_200_000, 800_000, 1_600_000,
            2_400_000, 1_000_000, 1_800_000, 400_000, 0,
        ]
        let span = candleCount / (swings.count - 1)
        var points: [Components.Schemas.ChartPoint] = []
        for index in 0..<candleCount {
            let curve = (end - start) * Int64(index) / Int64(candleCount - 1)
            let segment = min(index / span, swings.count - 2)
            let within = Int64(index - segment * span)
            let slow = swings[segment] + (swings[segment + 1] - swings[segment]) * within / Int64(span)
            let ripple = Int64((index * 37) % 5 - 2) * 30_000
            let noise = index == candleCount - 1 ? 0 : slow + ripple
            let close = start + curve + noise
            let open = index == 0 ? start : points[index - 1].closeMicros
            points.append(
                Components.Schemas.ChartPoint(
                    t: Date(timeIntervalSince1970: TimeInterval(lastBar - Int64(candleCount - 1 - index) * 300)),
                    openMicros: open, highMicros: max(open, close) + 150_000, lowMicros: min(open, close) - 150_000,
                    closeMicros: close))
        }
        chart = Components.Schemas.AssetChart(
            range: ._1d, interval: ._5m, bucketSeconds: 300, points: points, empty: false,
            attribution: "Data provided by CoinGecko", nextBefore: nil, previousCloseMicros: start)
    }

    fileprivate mutating func makeLoss() {
        asset.changeBps = -444
        var state: UInt64 = 0x9E37_79B9_7F4A_7C15
        func next(_ bound: Int64) -> Int64 {
            state = state &* 6_364_136_223_846_793_005 &+ 1_442_695_040_888_963_407
            return Int64(state >> 33) % bound
        }
        let start: Int64 = 172_800_000
        let lastBar: Int64 = 1_790_085_300
        var close = start
        var points: [Components.Schemas.ChartPoint] = []
        for index in 0..<candleCount {
            let open = close
            close = max(open + next(1_600_000) - 823_000, 1_000_000)
            let high = max(open, close) + next(700_000)
            let low = min(open, close) - next(700_000)
            points.append(
                Components.Schemas.ChartPoint(
                    t: Date(timeIntervalSince1970: TimeInterval(lastBar - Int64(candleCount - 1 - index) * 300)),
                    openMicros: open, highMicros: high, lowMicros: low, closeMicros: close))
        }
        chart = Components.Schemas.AssetChart(
            range: ._1d, interval: ._5m, bucketSeconds: 300, points: points, empty: false,
            attribution: "Data provided by CoinGecko", nextBefore: nil, previousCloseMicros: start)
    }
}

final class AssetDetailSampleHarnessEntry: SampleHarnessEntry {
    @MainActor
    override class func root(arguments: [String], auth: PrivyAuthService) -> AnyView? {
        return scenarioRoot(
            AssetDetailSampleScenario.self, flag: AssetDetailSampleScenario.launchArgument, arguments: arguments
        ) { scenario in
            let script = scenario.script
            SampleAPIProtocol.install(script)
            MarketsSampleCatalog.install(watched: [.open, .about].contains(scenario) ? [script.asset.symbol] : [])
            AssetDetailPane.initial = [.about, .aboutSparse].contains(scenario) ? .about : .discussion
            let frame = SampleAppFrame(auth: auth, tab: .stocks, routes: [AssetRoute(symbol: script.asset.symbol)])
            guard scenario == .statsInfo else { return AnyView(frame) }
            let facts = MarketStatsFacts(script.asset)
            return AnyView(frame.sheet(isPresented: .constant(true)) { AssetMarketStatsInfo(facts: facts) })
        }
    }
}
#endif
