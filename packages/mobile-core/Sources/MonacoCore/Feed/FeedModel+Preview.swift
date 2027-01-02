import Foundation

#if DEBUG
import HTTPTypes
import MonacoAPI
import OpenAPIRuntime
import Synchronization

extension FeedModel {
    public enum PreviewMode: String, Sendable {
        case items
        case empty
        case quietWithEarlier
        case failed
        case followsNobody
        case loadMoreFailed
        case pnlPrivate
        case loading
        case offline
    }

    public static func preview(_ mode: PreviewMode, clock: any Clock<Duration>) -> FeedModel {
        FeedModel(
            api: previewClient(FeedPreviewTransport(mode: mode)),
            viewerID: mode == .followsNobody ? "01890a5d-ac96-774b-bcce-b302099a8058" : nil,
            hints: FeedPreviewHints(),
            clock: clock,
            now: { Date(timeIntervalSinceNow: mode == .offline ? -20 * 60 : 0) })
    }

}

extension FeedPeopleModel {
    public static func preview() -> FeedPeopleModel {
        FeedPeopleModel(api: FeedModel.previewClient(FeedPreviewTransport(mode: .items)))
    }
}

extension FeedItemDetailModel {
    public enum PreviewMode: String, Sendable {
        case ready
        case empty
        case replying
        case sending
        case failed
        case unavailable
        case poll
        case logan
        case end
    }

    public static let previewItemID = FeedPreviewFixtures.postItem.id

    public static func preview(_ mode: PreviewMode, clock: any Clock<Duration>) -> FeedItemDetailModel {
        FeedItemDetailModel(
            itemID: previewItemID, viewerID: "viewer",
            api: FeedModel.previewClient(FeedPostPreviewTransport(mode: mode)),
            hints: FeedPreviewHints(), clock: clock)
    }
}

extension FeedModel {
    fileprivate static func previewClient(_ transport: any ClientTransport) -> APIClient {
        APIClient(
            serverURL: URL(string: "http://127.0.0.1:9") ?? URL(fileURLWithPath: "/"),
            tokens: FeedPreviewTokens(),
            transport: transport)
    }
}

enum FeedPreviewFixtures {
    static let cabalID = "00000000-0000-7000-8000-0000000fc002"
    static let newCabalID = "00000000-0000-7000-8000-0000000fc003"

    static let items: [Components.Schemas.FeedItem] = reacted([
        priyasProposal,
        kaisSale,
        Components.Schemas.FeedItem.results[0],
        Components.Schemas.FeedItem.results[1],
        item(
            4, kind: "reply", cabal: "Tech Titans", actor: 6, symbol: "TSLAx",
            title: "Logan replied to Sell TSLA", detail: "TSLA · Replied to Sell TSLA",
            body: "Taking profit here is the right call before the deliveries print.", comments: 2, minutes: 70,
            likes: 5, returnBps: 310, figures: .init(action: "sell")),
        item(
            5, kind: "member_joined", cabal: "Big Ballers", actor: 7, symbol: nil,
            title: "Nora joined Big Ballers", detail: nil, minutes: 95, likes: 2, figures: .init()),
        Components.Schemas.FeedItem.results[4],
        Components.Schemas.FeedItem.results[2],
        priyasLoss,
        Components.Schemas.FeedItem.results[3],
        unfilledPass,
        tradeFailedPass,
        votedProposal,
        outsiderProposal,
    ])

    static let priyasProposal: Components.Schemas.FeedItem = {
        var item = Self.item(
            1, kind: "proposal", cabal: "AC Capital", actor: 3, symbol: "NVDAx",
            title: "Priya proposed buying $400.00 of NVIDIA in AC Capital", detail: "Voting open",
            body: "Earnings next week. I want more before, and we can add on a dip.",
            comments: 6, minutes: 120, likes: 18, returnBps: 820, canVote: true,
            figures: .init(
                action: "buy", usdcMicros: 400_000_000, assetName: "NVIDIA", shareOfPotBps: 200,
                vote: (yes: 4, no: 1, voters: 8, needed: 5, endsInHours: 4.1)))
        item.reactions = [.init(emoji: "\u{2764}\u{FE0F}", count: 18, mine: true)]
        item.reactionCount = 18
        return item
    }()

    static let kaisSale = derivedResult(
        number: 23, from: Components.Schemas.FeedItem.results[1], minutesAgo: 60 * 5
    ) { item in
        item.actorId = String(format: "00000000-0000-7000-8000-0000000fb%03d", 8)
        item.actorName = "Kai"
        item.title = "Kai's sale of $480 of AAPL in Tech Titans passed 3–1"
        item.body = "Taking the win before earnings."
        item.returnBps = 620
        item.replyCount = 4
        item.reactions = [.init(emoji: "\u{2764}\u{FE0F}", count: 31, mine: false)]
        item.reactionCount = 31
        let start = Date(timeIntervalSinceNow: -22 * 86_400)
        let climb: [Int64] = [
            440, 443, 441, 446, 444, 447, 445, 449, 451, 450, 448, 452, 458, 456, 460, 459, 463, 461, 462, 464, 463,
            466, 465, 469, 467, 471, 470, 474, 473, 480,
        ]
        item.chart = Chart(
            points: climb.enumerated().map { index, price in
                .init(at: start.addingTimeInterval(TimeInterval(index * 64_055)), priceMicros: price * 1_000_000)
            },
            markers: [
                .init(at: start, side: .buy, priceMicros: 440_000_000),
                .init(at: start.addingTimeInterval(21.5 * 86_400), side: .sell, priceMicros: 480_000_000),
            ])
    }

    static let leaders: [Components.Schemas.LeaderboardRow] = [("Mia", 2_100), ("Leo", 1_840), ("Rex", 1_590)]
        .enumerated().map { index, leader in
            .sample(
                rank: Int32(index + 1), id: String(format: "00000000-0000-7000-8000-0000000fb%03d", 20 + index),
                name: leader.0, returnBps: leader.1)
        }

    static let contact = Components.Schemas.ContactMatch(
        userId: "00000000-0000-7000-8000-0000000fb008", handle: "kai", displayName: "Kai", photoUrl: nil,
        followedByMe: false)

    static let votedProposal = item(
        30, kind: "proposal", cabal: "Tech Titans", actor: 2, symbol: "AAPLx",
        title: "Leo proposed buying $250.00 of Apple in Tech Titans", detail: "Voting open", minutes: 40, likes: 3,
        canVote: true, myBallot: .yes,
        figures: .init(
            action: "buy", usdcMicros: 250_000_000, assetName: "Apple",
            vote: (yes: 3, no: 1, voters: 6, needed: 4, endsInHours: 52)))

    static let outsiderProposal = item(
        31, kind: "proposal", cabal: "Degens", actor: 4, symbol: "TSLAx",
        title: "Sam proposed selling Tesla in Degens", detail: "Voting open", minutes: 55, likes: 1,
        figures: .init(
            action: "sell", assetName: "Tesla", tokenAmount: 150_000_000, tokenDecimals: 8,
            vote: (yes: 2, no: 2, voters: 5, needed: 3, endsInHours: 6)))

    private static func reacted(_ items: [Components.Schemas.FeedItem]) -> [Components.Schemas.FeedItem] {
        items.map { item in
            var item = item
            if item.reactions.isEmpty {
                item.reactions = [.init(emoji: "💪", count: 3, mine: false), .init(emoji: "👀", count: 2, mine: false)]
                item.reactionCount = 5
            }
            return item
        }
    }

    private typealias Chart = Components.Schemas.FeedItem.ChartPayload

    private static func derivedResult(
        number: Int, from base: Components.Schemas.FeedItem, minutesAgo: Double,
        edit: (inout Components.Schemas.FeedItem) -> Void
    ) -> Components.Schemas.FeedItem {
        var item = base
        item.id = String(format: "00000000-0000-7000-8000-0000000fe%03d", number)
        item.createdAt = Date(timeIntervalSinceNow: -minutesAgo * 60)
        item.updatedAt = item.createdAt
        edit(&item)
        return item
    }

    static let priyasLoss = derivedResult(
        number: 20, from: Components.Schemas.FeedItem.results[1], minutesAgo: 60 * 24 * 5
    ) { item in
        item.actorName = "Priya"
        item.symbol = "AMZNx"
        item.assetName = "AMZN"
        item.usdcMicros = 250_000_000
        item.cabalName = "Degens"
        item.returnBps = -210
        item.title = "Priya's sale of $250 of AMZN in Degens passed 3–1"
        item.chart = item.chart.map { chart in
            let mirror = (chart.points.first?.priceMicros ?? 0) + (chart.points.last?.priceMicros ?? 0)
            return Chart(
                points: chart.points.map { .init(at: $0.at, priceMicros: mirror - $0.priceMicros) },
                markers: chart.markers.map { .init(at: $0.at, side: $0.side, priceMicros: mirror - $0.priceMicros) })
        }
    }

    static let unfilledPass = derivedResult(
        number: 21, from: Components.Schemas.FeedItem.results[0], minutesAgo: 25
    ) { item in
        item.symbol = "MSFTx"
        item.assetName = "MSFT"
        item.fillState = .pending
        item.filledTokenAmount = nil
        item.filledUsdcMicros = nil
        item.filledAt = nil
        item.returnBps = nil
        item.chart = nil
    }

    static let tradeFailedPass = derivedResult(
        number: 22, from: Components.Schemas.FeedItem.results[0], minutesAgo: 60 * 24 * 3
    ) { item in
        item.symbol = "GOOGLx"
        item.assetName = "GOOGL"
        item.fillState = .failed
        item.tradeFailed = true
        item.filledTokenAmount = nil
        item.filledUsdcMicros = nil
        item.filledAt = nil
        item.returnBps = nil
        item.chart = nil
    }

    static let olderItems: [Components.Schemas.FeedItem] = reacted([
        item(
            9, kind: "trade", cabal: "Big Ballers", actor: 1, symbol: "GOOGLx",
            title: "Big Ballers bought $600.00 of Alphabet", detail: "Filled at $200.00", comments: 1,
            minutes: 60 * 26, likes: 4, returnBps: 820,
            figures: .init(
                action: "buy", usdcMicros: 600_000_000, assetName: "Alphabet", tokenAmount: 300_000_000,
                tokenDecimals: 8, priceMicros: 200_000_000))
    ])

    static let outsideItems: [Components.Schemas.FeedItem] = {
        var ivan = Components.Schemas.FeedItem.results[4]
        ivan.actorName = "Ivan"
        ivan.title = "Ivan’s sale of $900 of TSLA in Tech Titans failed 2–2"
        let proposals = Components.Schemas.FeedItem.publicProposals.enumerated().map { index, proposal in
            var proposal = proposal
            proposal.action = "buy"
            proposal.usdcMicros = index == 0 ? 250_000_000 : 300_000_000
            if index == 1 {
                proposal.symbol = "Stripe"
                proposal.assetKind = .preIpo
            }
            return proposal
        }
        return proposals + [Components.Schemas.FeedItem.results[2], ivan]
    }()

    static func earlierItems() -> [Components.Schemas.FeedItem] {
        [items[8], olderItems[0]].enumerated().map { index, item in
            var item = item
            item.createdAt = Date(timeIntervalSinceNow: -TimeInterval(8 + index) * 24 * 60 * 60)
            item.updatedAt = item.createdAt
            return item
        }
    }

    static func hidingReturns(_ items: [Components.Schemas.FeedItem]) -> [Components.Schemas.FeedItem] {
        items.map { item in
            var item = item
            if item.actorId != nil {
                item.return1mBps = nil
                item.returnPrivate = true
            }
            return item
        }
    }

    private static let actorNames = ["Mia", "Leo", "Priya", "Sam", "Jordan", "Logan", "Nora"]

    struct Figures {
        var action: String?
        var usdcMicros: Int64?
        var assetName: String?
        var tokenAmount: Int64?
        var tokenDecimals: Int?
        var priceMicros: Int64?
        var shareOfPotBps: Int64?
        var changeBps: Int64?
        var markMicros: Int64?
        var prevCloseMicros: Int64?
        var vote: (yes: Int, no: Int, voters: Int, needed: Int, endsInHours: Double)?
    }

    private static func item(
        _ number: Int, kind: String, cabal: String?, cabalID: String = cabalID, actor: Int?, symbol: String?,
        title: String, detail: String?, body: String? = nil, tone: String = "neutral", comments: Int32 = 0,
        minutes: Double, likes: Int32, returnBps: Int64? = nil, canVote: Bool = false,
        myBallot: Components.Schemas.FeedItem.MyBallotPayload? = nil, figures: Figures
    ) -> Components.Schemas.FeedItem {
        let created = Date(timeIntervalSinceNow: -minutes * 60)
        let proposal = ["proposal", "threshold", "reply"].contains(kind)
        return Components.Schemas.FeedItem(
            id: String(format: "00000000-0000-7000-8000-0000000fe%03d", 100 + number), kind: kind, refType: kind,
            refId: String(format: "00000000-0000-7000-8000-0000000fa%03d", 100 + number),
            cabalId: cabal.map { _ in cabalID }, cabalName: cabal,
            actorId: actor.map { String(format: "00000000-0000-7000-8000-0000000fb%03d", $0) },
            actorName: actor.map { actorNames[$0 - 1] }, actorPhotoUrl: nil,
            assetId: symbol.map { _ in String(format: "00000000-0000-7000-8000-0000000fd%03d", number) },
            symbol: symbol, title: title, detail: detail, body: body, status: nil, tone: tone,
            action: figures.action, usdcMicros: figures.usdcMicros, assetName: figures.assetName,
            tokenAmount: figures.tokenAmount, tokenDecimals: figures.tokenDecimals, priceMicros: figures.priceMicros,
            shareOfPotBps: figures.shareOfPotBps, changeBps: figures.changeBps, markMicros: figures.markMicros,
            prevCloseMicros: figures.prevCloseMicros,
            proposalId: proposal ? String(format: "00000000-0000-7000-8000-0000000fa%03d", 100 + number) : nil,
            commentCount: comments,
            threadItemId: String(format: "00000000-0000-7000-8000-0000000fe%03d", number),
            replyCount: comments, canReply: true, canReact: true, replyRule: .anyone, myBallot: myBallot,
            canVote: canVote,
            replyRuleCabalName: nil,
            likeCount: likes, likedByMe: false, reactions: [], reactionCount: 0,
            tally: figures.vote.map { .init(yes: $0.yes, no: $0.no, voters: $0.voters, needed: $0.needed) },
            expiresAt: figures.vote.map { Date(timeIntervalSinceNow: $0.endsInHours * 3600) },
            tradeFailed: false, return1mBps: returnBps, returnPrivate: false,
            createdAt: created, updatedAt: created)
    }
}

extension FeedPreviewFixtures {
    static let postItem = kaisSale

    static let loganSale: Components.Schemas.FeedItem = {
        var item = Components.Schemas.FeedItem.results.first { $0.title.hasPrefix("Logan's sale") } ?? postItem
        item.reactions = [.init(emoji: "💰", count: 4, mine: false), .init(emoji: "🙌", count: 2, mine: false)]
        item.reactionCount = 6
        return item
    }()

    static let loganThreads: [Components.Schemas.CommentThread] =
        Components.Schemas.CommentThread.loganAAPLThread.filter { $0.comment.id != "aapl-jordan" }

    static let threads: [Components.Schemas.CommentThread] = [
        .init(
            comment: .sample(
                "c1", author: "Nora", body: "You always sell the week before it runs.", minutesAgo: 245,
                reactions: [.init(emoji: "\u{2764}\u{FE0F}", count: 14, mine: false)]),
            replies: [
                .sample(
                    "c2", author: "Kai", parent: "c1", body: "And I always sleep fine.", minutesAgo: 240,
                    reactions: [.init(emoji: "\u{2764}\u{FE0F}", count: 22, mine: false)])
            ]),
        .init(
            comment: .sample(
                "c3", author: "Sam", body: "Same. Out at $180.", minutesAgo: 185,
                reactions: [.init(emoji: "\u{2764}\u{FE0F}", count: 5, mine: false)]),
            replies: []),
    ]
}

private actor FeedPreviewPager {
    private var failedOnce = false

    func shouldFailNextPage() -> Bool {
        defer { failedOnce = true }
        return !failedOnce
    }
}

private struct FeedPreviewTransport: ClientTransport {
    let mode: FeedModel.PreviewMode
    private let pager = FeedPreviewPager()
    private let reactions = ReactionsSampleTransport(
        fails: false,
        reactions: Dictionary(
            (FeedPreviewFixtures.items + FeedPreviewFixtures.olderItems + FeedPreviewFixtures.outsideItems)
                .map { ($0.id, $0.reactions) },
            uniquingKeysWith: { first, _ in first }))

    init(mode: FeedModel.PreviewMode) {
        self.mode = mode
    }

    private static func peopleReply(
        _ request: HTTPRequest, operationID: String
    ) throws -> (HTTPResponse, HTTPBody?)? {
        switch operationID {
        case "getUser": return try Self.reply(Self.profile)
        case "getPeopleLeaderboard":
            var page = Components.Schemas.LeaderboardPage.samplePeople(range: ._1m, count: 0)
            page.rows = request.path?.contains("filter=friends") == true ? [] : FeedPreviewFixtures.leaders
            return try Self.reply(page)
        case "getMeContactsMatches":
            return try Self.reply(
                Components.Schemas.ContactMatchPage(items: [FeedPreviewFixtures.contact], nextCursor: nil))
        case "postUserFollow": return try Self.reply(Components.Schemas.FollowState(following: true))
        case "deleteUserFollow": return try Self.reply(Components.Schemas.FollowState(following: false))
        default: return nil
        }
    }

    func send(
        _ request: HTTPRequest,
        body: HTTPBody?,
        baseURL: URL,
        operationID: String
    ) async throws -> (HTTPResponse, HTTPBody?) {
        if mode == .failed { throw URLError(.notConnectedToInternet) }
        if mode == .loading { try await Task.sleep(for: .seconds(3600)) }
        if let reply = try Self.peopleReply(request, operationID: operationID) { return reply }
        if operationID == "putFeedLike" || operationID == "deleteFeedLike" {
            return (HTTPResponse(status: .noContent), nil)
        }
        if operationID == "putFeedReaction" || operationID == "deleteFeedReaction" {
            return try await reactions.send(request, body: body, baseURL: baseURL, operationID: operationID)
        }
        let params = URLComponents(string: request.path ?? "")?.queryItems ?? []
        let value = { (name: String) in params.first { $0.name == name }?.value }
        if mode == .loadMoreFailed, value("cursor") != nil {
            if await pager.shouldFailNextPage() { throw URLError(.notConnectedToInternet) }
            return try Self.reply(Components.Schemas.FeedPage(items: FeedPreviewFixtures.olderItems, nextCursor: nil))
        }
        let kinds = value("kind").map { Set($0.split(separator: ",").map(String.init)) }
        let shown =
            mode == .pnlPrivate
            ? FeedPreviewFixtures.hidingReturns(FeedPreviewFixtures.items) : FeedPreviewFixtures.items
        if value("scope") == "others" {
            return try Self.reply(Components.Schemas.FeedPage(items: FeedPreviewFixtures.outsideItems, nextCursor: nil))
        }
        if mode == .quietWithEarlier {
            let earlier = FeedPreviewFixtures.earlierItems()
            return try Self.reply(Components.Schemas.FeedPage(items: earlier, nextCursor: nil))
        }
        let items =
            mode == .empty || mode == .followsNobody
            ? []
            : shown.filter { kinds?.contains($0.kind) ?? true }
        let more = mode == .loadMoreFailed ? "older" : nil
        return try Self.reply(Components.Schemas.FeedPage(items: items, nextCursor: more))
    }

    fileprivate static let profile = Components.Schemas.PublicProfile(
        id: "01890a5d-ac96-774b-bcce-b302099a8058", handle: "maya", displayName: "Maya Angelou",
        photoUrl: nil, bio: nil, createdAt: Date(timeIntervalSince1970: 1_759_233_600), cabalCount: 0,
        followerCount: 0, followingCount: 0, followedByMe: false, blockedByMe: false,
        returnPeriod: ._1m, returnPrivate: false, crown: false, cabalsInCommon: 0)

    fileprivate static func reply(_ value: some Encodable) throws -> (HTTPResponse, HTTPBody?) {
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        var response = HTTPResponse(status: .ok)
        response.headerFields[.contentType] = "application/json"
        return (response, HTTPBody(try encoder.encode(value)))
    }
}

extension FeedItemDetailModel.PreviewMode {
    fileprivate var isLogan: Bool { self == .logan || self == .end }
}

private struct FeedPostPreviewTransport: ClientTransport {
    let mode: FeedItemDetailModel.PreviewMode

    func send(
        _: HTTPRequest,
        body: HTTPBody?,
        baseURL _: URL,
        operationID: String
    ) async throws -> (HTTPResponse, HTTPBody?) {
        switch operationID {
        case "getFeedItem":
            if mode == .unavailable { return Self.notFound() }
            let detail = Components.Schemas.FeedItemDetail(
                item: mode.isLogan ? FeedPreviewFixtures.loganSale : FeedPreviewFixtures.postItem, visible: true,
                canComment: true)
            return try FeedPreviewTransport.reply(detail)
        case "getFeedComments":
            let threads =
                mode == .poll
                ? PollPreviewStore.shared.threads
                : mode == .empty ? [] : mode.isLogan ? FeedPreviewFixtures.loganThreads : FeedPreviewFixtures.threads
            return try FeedPreviewTransport.reply(Components.Schemas.CommentPage(items: threads, nextCursor: nil))
        case "getUser": return try FeedPreviewTransport.reply(FeedPreviewTransport.profile)
        case "postUserFollow": return try FeedPreviewTransport.reply(Components.Schemas.FollowState(following: true))
        case "deleteUserFollow": return try FeedPreviewTransport.reply(Components.Schemas.FollowState(following: false))
        case "postFeedComment":
            if mode == .sending { try await Task.sleep(for: .seconds(3600)) }
            if mode == .failed { throw URLError(.notConnectedToInternet) }
            if mode == .poll, let body {
                let request = try JSONDecoder().decode(
                    Components.Schemas.CreateCommentRequest.self, from: try await Data(collecting: body, upTo: 1 << 20))
                var created = try FeedPreviewTransport.reply(PollPreviewStore.shared.post(request))
                created.0.status = .created
                return created
            }
            var created = try FeedPreviewTransport.reply(Components.Schemas.Comment.sample("c9", mine: true))
            created.0.status = .created
            return created
        default:
            throw URLError(.unsupportedURL)
        }
    }

    private static func notFound() -> (HTTPResponse, HTTPBody?) {
        var response = HTTPResponse(status: .notFound)
        response.headerFields[.contentType] = "application/problem+json"
        let problem =
            #"{"type":"about:blank","title":"Not Found","status":404,"code":"feed_item_not_found","#
            + #""message":"That update isn’t available.","trace_id":"00000000000000000000000000000000","retryable":false}"#
        return (response, HTTPBody(problem))
    }
}

private struct FeedPreviewTokens: MonacoAPI.AccessTokenProvider {
    func accessToken() async throws -> String? { "preview-token" }
    func refreshedToken(replacing _: String) async throws -> String? { nil }
}

private struct FeedPreviewHints: HintSource {
    func hints(matching _: HintFilter) -> AsyncStream<Hint> {
        AsyncStream { $0.finish() }
    }
}

final class PollPreviewStore: Sendable {
    static let shared = PollPreviewStore()

    private let comments = Mutex<[Components.Schemas.Comment]>([])

    var threads: [Components.Schemas.CommentThread] {
        comments.withLock { $0.map { .init(comment: $0, replies: []) } }
    }

    func post(_ request: Components.Schemas.CreateCommentRequest) -> Components.Schemas.Comment {
        var comment = Components.Schemas.Comment.sample("poll-\(comments.withLock { $0.count })", mine: true)
        comment.body = nil
        if case .poll(let input) = request.attachment {
            comment.bodyDisplay = input.question
            comment.attachment = .poll(
                .init(
                    kind: .poll, question: input.question,
                    closesAt: Date(timeIntervalSinceNow: TimeInterval((input.closesInHours ?? 24) * 3600)),
                    closed: false,
                    options: input.options.enumerated().map { .init(position: $0.offset, label: $0.element, count: 0) },
                    total: 0))
        }
        comments.withLock { $0.append(comment) }
        return comment
    }

    func tally(_ commentID: String, _ position: Int?) throws -> Components.Schemas.PollState {
        try comments.withLock { all in
            guard let index = all.firstIndex(where: { $0.id == commentID }),
                case .poll(var poll) = all[index].attachment
            else { throw URLError(.badURL) }
            poll = CommentPollModel.applying(position: position, to: poll)
            all[index].attachment = .poll(poll)
            return .init(
                closesAt: poll.closesAt, closed: poll.closed, options: poll.options, total: poll.total,
                myPosition: poll.myPosition)
        }
    }
}

public struct PreviewPollVoting: PollVoting {
    public init() {}

    public func vote(commentID: String, position: Int) async throws -> Components.Schemas.PollState {
        try PollPreviewStore.shared.tally(commentID, position)
    }

    public func withdraw(commentID: String) async throws -> Components.Schemas.PollState {
        try PollPreviewStore.shared.tally(commentID, nil)
    }
}
#endif
