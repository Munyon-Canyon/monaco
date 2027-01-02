#if DEBUG
import Foundation
import MonacoAPI
import MonacoCore
import os
import Synchronization

nonisolated struct SampleAPIScript: Sendable {
    enum Mode: Sendable {
        case populated
        case empty
        case hang
        case balanceFails
        case cabalsUnavailable
        case assetsUnavailable
        case chartUnavailable
        case potUnavailable
        case offline
    }

    var mode = Mode.populated
    var role: String? = "creator"
    var pictureURL: String?
    var pictureWriteFails = false
    var balance = Components.Schemas.Balance.sample
    var user = Components.Schemas.PublicProfile.sampleOwn
    var asset = Components.Schemas.AssetDetail.googl
    var chart = Components.Schemas.AssetChart.candles
    var cabalCount = 1
    var candleCount = 300
    var sparseCandles = false
    var pot = Components.Schemas.CabalPot.sampleInvested
    var proposal: Components.Schemas.ProposalDetail?
    var membersOnlyReplies = false
    var comments: [Components.Schemas.CommentThread]?
    var commentsHaveMore = false
    var vote = VoteAnswer.ordinary
    var undo = UndoAnswer.accepted
    var pendingVotes: [Components.Schemas.PendingVote] = []
    var cashOut = Components.Schemas.CashOutPreview.sample
    var invites: [Components.Schemas.CabalInvite] = []
    var accessRequests: [Components.Schemas.CabalAccessRequest] = []
    var memberPage: Components.Schemas.CabalMemberPage?
    var viewerCanVote = false
    var proposalStatus = Components.Schemas.ProposalStatus.open
    var hidesProposals = false
    var accessRequest: (direction: String, status: String)?
    var joinMode: String?
    var unreadCount = 0
    var includesPausedStock = false
    var portfolio: Components.Schemas.MyPortfolio?
    var pnlHistory: Components.Schemas.MyPnlHistory?
    var homeCabals: [Components.Schemas.MyCabal] = []
    var ownershipBps: [String: Int32] = [:]
    var proposals: [String: Components.Schemas.ProposalDetail] = [:]
    var assets: [String: Components.Schemas.AssetDetail] = [:]
    var cabalBoard: [Components.Schemas.LeaderboardRow] = []
    var peopleBoard: [Components.Schemas.LeaderboardRow] = []
    var boardViewer: Components.Schemas.LeaderboardRow?
    var boardsFail = false
    var callBoard: Components.Schemas.CallBoard?
    var catchUpCount = 0
    var portfolioReadsBeforeFailing: Int?
    var pendingVotesFail = false
    var pendingVotesHang = false
    var closedProposals: [Components.Schemas.Proposal] = []
    var cabalTrades: [Components.Schemas.Proposal] = []
    var closedProposalsFail = false
    var closedProposalsHang = false
    var catalog: [Components.Schemas.AssetSummary] = []
    var invitePreview = InvitePreview.frame
    var held: Components.Schemas.HeldList?
    var assetFeed: [Components.Schemas.FeedItem] = []
    var foundPosts: [Components.Schemas.FeedItem] = []
    var foundPeople: [Components.Schemas.UserSummary] = []
    var foundCabals: [Components.Schemas.CabalSearchItem] = []
    var homeFeed: [Components.Schemas.FeedItem] = []
    var cabalEdit: (@Sendable (inout Components.Schemas.Cabal) -> Void)?
    var openProposal: Components.Schemas.Proposal?
    var valueHistory: Components.Schemas.CabalValueHistory?
    var friendsBoard: Components.Schemas.LeaderboardPage?
    var userCabals = Components.Schemas.UserCabals.sample
    var userActivity = Components.Schemas.UserActivityPage.sampleOwn
    var followers = Components.Schemas.FollowsPage.sampleEmpty
    var following = Components.Schemas.FollowsPage.sampleEmpty
    var failingPaths: [String: Int] = [:]
    var isWorstCase = false

    enum VoteAnswer: Sendable, Equatable {
        case ordinary
        case settles
        case refused(status: Int, code: String, message: String)
        case dropped
    }

    enum UndoAnswer: Sendable, Equatable {
        case accepted
        case refused(status: Int, code: String, message: String)
        case dropped
    }

    enum InvitePreview: Sendable {
        case frame
        case noProposal
        case hang
        case fail
    }
}

nonisolated final class SampleAPIProtocol: URLProtocol {
    private static let script = Mutex(SampleAPIScript())
    private static let registered = Mutex(false)
    private static let createdName = Mutex<String?>(nil)
    private static let castChoice = Mutex<String?>(nil)
    private static let postedComments = Mutex<[Components.Schemas.Comment]>([])
    private static let proposalThreads: [Components.Schemas.CommentThread] = [
        Components.Schemas.CommentThread.samples[0],
        Components.Schemas.CommentThread(
            comment: .sample(
                "c4", author: "Sam", body: "In.", minutesAgo: 3,
                quote: .sample("c-logan", author: "Logan", excerpt: "44% NVDA after this."),
                reactions: [.init(emoji: "❤️", count: 1, mine: false)]),
            replies: []),
    ]
    private static let portfolioReads = Mutex(0)

    private static let log = Logger(subsystem: "xyz.monacolabs.app", category: "SampleAPI")
    private static let unhandledLog = Mutex<[String]>([])

    static var unhandledRequests: [String] { unhandledLog.withLock { $0 } }

    @MainActor static func install(_ next: SampleAPIScript) {
        var next = next
        next.isWorstCase = ProcessInfo.processInfo.arguments.contains("-MonacoWorstData")
        script.withLock { $0 = next }
        unhandledLog.withLock { $0 = [] }
        let needsRegistering = registered.withLock { done in
            defer { done = true }
            return !done
        }
        if needsRegistering { URLProtocol.registerClass(SampleAPIProtocol.self) }
    }

    override class func canInit(with request: URLRequest) -> Bool {
        request.url?.path.hasPrefix("/v1/") == true && request.url?.host != "127.0.0.1"
    }

    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func stopLoading() {}

    override func startLoading() {
        let script = Self.script.withLock { $0 }
        guard script.mode != .hang, let url = request.url else { return }
        if Self.hangs(url.path, script) { return }
        if script.mode == .offline {
            client?.urlProtocol(self, didFailWithError: URLError(.notConnectedToInternet))
            return
        }
        let method = request.httpMethod ?? "GET"
        if method == "POST", url.path == "/v1/cabals" {
            Self.createdName.withLock { $0 = requestObject()?["name"] as? String }
        }
        if method == "POST", url.path.hasSuffix("/votes") {
            if script.vote == .dropped {
                client?.urlProtocol(self, didFailWithError: URLError(.networkConnectionLost))
                return
            }
            Self.castChoice.withLock { $0 = requestObject()?["choice"] as? String }
        }
        if method == "DELETE", url.path.hasSuffix("/votes"), script.undo == .dropped {
            client?.urlProtocol(self, didFailWithError: URLError(.networkConnectionLost))
            return
        }
        if method == "POST", url.path.hasSuffix("/comments") {
            Self.recordComment(requestObject())
        }
        let items = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems ?? []
        let query = Dictionary(items.compactMap { item in item.value.map { (item.name, $0) } }) { first, _ in first }
        let reply =
            Self.invitePreviewReply(path: url.path, script: script)
            ?? Self.reply(path: url.path, method: method, query: query, script: script)
        if reply.isUnhandled {
            Self.unhandledLog.withLock { $0.append("\(method) \(url.path)") }
            Self.log.error("Not in the sample data: \(method, privacy: .public) \(url.path, privacy: .public)")
        }
        let response = HTTPURLResponse(
            url: url, statusCode: reply.status, httpVersion: "HTTP/1.1",
            headerFields: ["Content-Type": reply.contentType].merging(reply.headers) { first, _ in first }
        )
        guard let response else { return }
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: script.isWorstCase ? WorstCase.rewrite(reply.body) : reply.body)
        client?.urlProtocolDidFinishLoading(self)
    }

    private static func hangs(_ path: String, _ script: SampleAPIScript) -> Bool {
        (script.invitePreview == .hang && path.hasPrefix("/v1/referrals/"))
            || (script.pendingVotesHang && path == "/v1/me/pending-votes")
            || (script.closedProposalsHang && path == "/v1/me/proposals")
    }

    private func requestObject() -> [String: Any]? {
        var body = request.httpBody
        if body == nil, let stream = request.httpBodyStream {
            stream.open()
            defer { stream.close() }
            var collected = Data()
            var buffer = [UInt8](repeating: 0, count: 4_096)
            while stream.hasBytesAvailable {
                let count = stream.read(&buffer, maxLength: buffer.count)
                if count <= 0 { break }
                collected.append(buffer, count: count)
            }
            body = collected
        }
        guard let body else { return nil }
        return try? JSONSerialization.jsonObject(with: body) as? [String: Any]
    }

    private struct Reply {
        var status = 200
        var contentType = "application/json"
        var headers: [String: String] = [:]
        var body: Data
        var isUnhandled = false
    }

    private static func unhandled() -> Reply {
        var reply = problem(404, "not_found", "Not in the sample data.")
        reply.isUnhandled = true
        return reply
    }

    private static func json(_ value: some Encodable) -> Reply {
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        return Reply(body: (try? encoder.encode(value)) ?? Data("{}".utf8))
    }

    private static func raw(_ text: String) -> Reply { Reply(body: Data(text.utf8)) }

    private static func problem(_ status: Int, _ code: String, _ message: String) -> Reply {
        Reply(
            status: status, contentType: "application/problem+json",
            body: Data(
                #"{"type":"about:blank","title":"\#(message)","status":\#(status),"code":"\#(code)","message":"\#(message)","trace_id":"sample","retryable":false}"#
                    .utf8))
    }

    private static func reply(path: String, method: String, query: [String: String], script: SampleAPIScript) -> Reply {
        let range = query["range"]
        let empty = script.mode == .empty
        if script.mode == .cabalsUnavailable,
            ["/v1/me/cabals", "/v1/me/portfolio", "/v1/leaderboards/cabals"].contains(path)
        {
            return problem(503, "unavailable", "Cabals can't be read right now.")
        }
        if method == "POST", path == "/v1/cabals" {
            var created = Components.Schemas.Cabal.sample(role: "creator")
            created.id = CabalsTabSampleData.createdCabalID
            created.name = createdName.withLock { $0 } ?? created.name
            var reply = json(created)
            reply.status = 201
            return reply
        }
        let parts = path.split(separator: "/").map(String.init)
        if let failure = failureReply(path: path, method: method, script: script) { return failure }
        if parts.count >= 3, parts[1] == "cabals", UUID(uuidString: parts[2]) != nil || parts[2].count > 8 {
            let tail = Array(parts.dropFirst(3))
            return proposeReply(id: parts[2], tail: tail, method: method, query: query, script: script)
                ?? membersReply(id: parts[2], tail: tail, method: method, query: query, script: script)
                ?? cabalReply(
                    id: parts[2], tail: tail, method: method, range: range, filter: query["filter"], script: script)
        }
        if parts.count >= 3, parts[1] == "proposals" {
            return proposalReply(
                id: parts[2], tail: Array(parts.dropFirst(3)), method: method, query: query, script: script)
        }
        if parts.count >= 2, parts[1] == "assets" {
            return assetReply(tail: Array(parts.dropFirst(2)), query: query, script: script)
        }
        if let own = socialReply(path: path, script: script) ?? ownReply(path: path, parts: parts, script: script) {
            return own
        }
        switch path {
        case "/v1/leaderboards/people", "/v1/leaderboards/cabals", "/v1/leaderboards/calls":
            return boardReply(path: path, script: script, empty: empty)
        case "/v1/feed":
            return feedReply(query: query, script: script, empty: empty)
        default:
            if path.hasPrefix("/v1/feed/") {
                return feedItemReply(id: String(path.dropFirst("/v1/feed/".count)), script: script)
            }
            return unhandled()
        }
    }
}

nonisolated extension SampleAPIProtocol {
    private static func failureReply(path: String, method: String, script: SampleAPIScript) -> Reply? {
        if let status = script.failingPaths.first(where: { path.hasSuffix($0.key) })?.value {
            return problem(status, status == 404 ? "user_not_found" : "unavailable", "This can't be read right now.")
        }
        if method == "PUT" || method == "DELETE", path.hasSuffix("/picture"), script.pictureWriteFails {
            return problem(413, "picture_invalid", "Picture must be at most 2MB.")
        }
        return nil
    }

    private static func invitePreviewReply(path: String, script: SampleAPIScript) -> Reply? {
        let parts = path.split(separator: "/").map(String.init)
        guard parts.count == 5, parts[1] == "referrals", parts[3] == "cabals" else { return nil }
        let cabalID = parts[4]
        guard script.invitePreview != .fail else {
            return problem(503, "unavailable", "The invite can't be read right now.")
        }
        var preview =
            script.invitePreview == .noProposal
            ? Components.Schemas.ReferralCabal.sampleNoOpenProposal : .sample
        preview.cabal?.id = cabalID
        preview.cabal?.name = Components.Schemas.Cabal.sample(role: nil).name
        preview.openProposal?.expiresAt = WallClock.now().addingTimeInterval(4 * 3_600 + 600)
        var reply = json(preview)
        reply.headers["Cache-Control"] = "no-cache"
        return reply
    }

    private static func feedItemReply(id: String, script: SampleAPIScript) -> Reply {
        var item = Components.Schemas.FeedItem.samples[0]
        item.id = id
        if script.membersOnlyReplies {
            item.canReply = false
            item.replyRule = .members
            item.replyRuleCabalName = script.proposal?.cabalName
        }
        return json(Components.Schemas.FeedItemDetail(item: item, visible: true, canComment: true))
    }

    private static func ownReply(path: String, parts: [String], script: SampleAPIScript) -> Reply? {
        if path.hasPrefix("/v1/me") { return meReply(path: path, script: script) }
        guard parts.count >= 3, parts[1] == "users" else { return nil }
        if parts.count == 4 {
            switch parts[3] {
            case "cabals": return json(script.userCabals)
            case "activity": return json(script.userActivity)
            case "followers": return json(script.followers)
            case "following": return json(script.following)
            default: return nil
            }
        }
        var user = script.user
        user.id = parts[2]
        return json(user)
    }

    private static func meReply(path: String, script: SampleAPIScript) -> Reply {
        let empty = script.mode == .empty
        switch path {
        case "/v1/me":
            return json(Components.Schemas.Me.sample)
        case "/v1/me/cabals":
            return myCabalsReply(script)
        case "/v1/me/balance":
            return script.mode == .balanceFails
                ? problem(503, "unavailable", "The balance can't be read right now.") : json(script.balance)
        case "/v1/me/referral-code":
            return json(Components.Schemas.MyReferralCode.sample)
        case "/v1/me/portfolio":
            return portfolioReply(script)
        case "/v1/me/pnl-history":
            return json(script.pnlHistory ?? (empty ? Components.Schemas.MyPnlHistory.sampleEmpty : .sampleCurve()))
        case "/v1/me/txns":
            return json(empty ? Components.Schemas.UserTxnPage.sampleEmpty : .sampleFirst)
        case "/v1/me/market-facts":
            return json(script.catalog.isEmpty ? Components.Schemas.MarketFacts.sampleEmpty : .sampleAndres)
        case "/v1/me/pending-votes":
            return pendingVotesReply(script)
        case "/v1/me/proposals":
            return closedProposalsReply(script)
        case "/v1/me/cabal-invites", "/v1/me/catch-up/count":
            return invitesReply(path: path, script: script)
        default:
            return path == "/v1/me/held" ? heldReply(script) : unhandled()
        }
    }

    private static func boardReply(path: String, script: SampleAPIScript, empty: Bool) -> Reply {
        if script.boardsFail { return problem(503, "unavailable", "The leaderboard can't be read right now.") }
        if path == "/v1/leaderboards/people", !script.peopleBoard.isEmpty {
            var page = Components.Schemas.LeaderboardPage.samplePeople(count: 0, me: script.boardViewer)
            page.rows = script.peopleBoard
            return json(page)
        }
        if path == "/v1/leaderboards/cabals", !script.cabalBoard.isEmpty {
            var page = Components.Schemas.LeaderboardPage.samplePeople(count: 0)
            page.board = "cabals"
            page.rows = script.cabalBoard
            return json(page)
        }
        if path == "/v1/leaderboards/calls" {
            return json(script.callBoard ?? .empty)
        }
        if path == "/v1/leaderboards/people", let board = script.friendsBoard { return json(board) }
        return json(Components.Schemas.LeaderboardPage.samplePeople(count: empty ? 0 : 3))
    }

    private static func invitesReply(path: String, script: SampleAPIScript) -> Reply {
        if path == "/v1/me/catch-up/count" { return json(Components.Schemas.CatchUpCount(count: script.catchUpCount)) }
        return json(script.invites)
    }

    private static func heldReply(_ script: SampleAPIScript) -> Reply {
        guard let held = script.held else { return problem(404, "not_found", "Not in the sample data.") }
        return json(held)
    }

    private static func feedReply(query: [String: String], script: SampleAPIScript, empty: Bool) -> Reply {
        let items: [Components.Schemas.FeedItem]
        if query["q"] != nil {
            items = script.foundPosts
        } else if let symbol = query["symbol"] {
            let status = query["status"]
            items = script.assetFeed.filter { $0.symbol == symbol && (status == nil || $0.status == status) }
        } else if ["mine", "others"].contains(query["scope"]), !script.homeFeed.isEmpty {
            items = script.homeFeed
        } else {
            items = empty ? [] : Components.Schemas.FeedItem.samples
        }
        return json(Components.Schemas.FeedPage(items: items, nextCursor: nil))
    }

    private static func myCabalsReply(_ script: SampleAPIScript) -> Reply {
        if !script.homeCabals.isEmpty { return json(script.homeCabals) }
        return script.mode == .empty ? raw("[]") : json(myCabals(script))
    }

    private static func portfolioReply(_ script: SampleAPIScript) -> Reply {
        let reads = portfolioReads.withLock { count in
            count += 1
            return count
        }
        if let allowed = script.portfolioReadsBeforeFailing, reads > allowed {
            return problem(503, "unavailable", "The portfolio can't be read right now.")
        }
        return json(script.portfolio ?? (script.mode == .empty ? .sampleEmpty : .sample))
    }

    private static func pendingVotesReply(_ script: SampleAPIScript) -> Reply {
        if script.pendingVotesFail { return problem(503, "unavailable", "Proposals can't be read right now.") }
        return json(script.pendingVotes)
    }

    private static func closedProposalsReply(_ script: SampleAPIScript) -> Reply {
        if script.closedProposalsFail { return problem(503, "unavailable", "Proposals can't be read right now.") }
        return json(Components.Schemas.ProposalList(proposals: script.closedProposals, nextCursor: nil))
    }

    private static func potReply(id: String, script: SampleAPIScript) -> Reply {
        if script.mode == .potUnavailable { return problem(503, "unavailable", "The pot can't be read right now.") }
        var pot = script.mode == .empty ? Components.Schemas.CabalPot.sampleZero : script.pot
        pot.cabalId = id
        if let bps = script.ownershipBps[id] { pot.me?.sliceBps = bps }
        return json(pot)
    }

    private static func myCabals(_ script: SampleAPIScript) -> [Components.Schemas.MyCabal] {
        (0..<script.cabalCount).map { index in
            index == 0
                ? myCabal(id: Components.Schemas.Cabal.sample(role: nil).id, script)
                : myCabal(id: CabalsTabSampleData.createdCabalID, name: "Friday Fund", script)
        }
    }

    private static func proposalReply(
        id: String, tail: [String], method: String, query: [String: String], script: SampleAPIScript
    ) -> Reply {
        guard var proposal = script.proposals[id] ?? script.proposal else {
            return problem(503, "unavailable", "Proposals can't be read right now.")
        }
        proposal.id = id
        switch (method, tail.first) {
        case ("GET", nil):
            return json(castApplied(proposal, script))
        case ("GET", "votes"):
            return votesReply(proposal)
        case ("POST", "votes"):
            if case .refused(let status, let code, let message) = script.vote {
                castChoice.withLock { $0 = nil }
                return problem(status, code, message)
            }
            let choice = Components.Schemas.BallotChoice(rawValue: castChoice.withLock { $0 } ?? "") ?? .yes
            let cast = castApplied(proposal, script, choice: choice)
            let settles = script.vote == .settles
            return json(
                Components.Schemas.VoteResult(
                    myVote: cast.myVote.map {
                        .init(
                            order: $0.order, of: $0.of, yesOrder: $0.yesOrder, noOrder: $0.noOrder,
                            decided: $0.decided)
                    } ?? .init(order: 1, of: 1, yesOrder: 0, noOrder: 0, decided: false),
                    proposalId: proposal.id, status: cast.status, tally: cast.tally, myBallot: choice,
                    undoUntil: settles ? nil : Date(timeIntervalSinceNow: 15)))
        case ("DELETE", "votes"):
            if case .refused(let status, let code, let message) = script.undo {
                return problem(status, code, message)
            }
            castChoice.withLock { $0 = nil }
            return json(
                Components.Schemas.RetractVoteResult(
                    proposalId: proposal.id, status: proposal.status, tally: proposal.tally))
        case ("GET", "comments"):
            let isFirstPage = query["cursor"] == nil
            return json(
                Components.Schemas.ProposalCommentPage(
                    feedObjectId: "01920000-0000-7000-8000-000000000007",
                    items: isFirstPage ? threadsWithPosted(script.comments ?? proposalThreads) : [],
                    nextCursor: isFirstPage && script.commentsHaveMore ? "sample-next" : nil))
        case ("POST", "comments"):
            guard let posted = postedComments.withLock({ $0.last }) else {
                return problem(400, "invalid_request", "No comment in the request.")
            }
            var reply = json(posted)
            reply.status = 201
            return reply
        default:
            return unhandled()
        }
    }

    private static func castApplied(
        _ detail: Components.Schemas.ProposalDetail, _ script: SampleAPIScript,
        choice: Components.Schemas.BallotChoice? = nil
    ) -> Components.Schemas.ProposalDetail {
        let sent = castChoice.withLock { $0 }.flatMap(Components.Schemas.BallotChoice.init(rawValue:))
        guard let choice = choice ?? sent else { return detail }
        var cast = detail
        if choice == .yes { cast.tally.yes += 1 } else { cast.tally.no += 1 }
        cast.myBallot = .init(rawValue: choice.rawValue)
        let settles = script.vote == .settles
        cast.myVote = .init(
            order: cast.tally.yes + cast.tally.no, of: cast.tally.voters, yesOrder: choice == .yes ? cast.tally.yes : 0,
            noOrder: choice == .no ? cast.tally.no : 0, decided: settles)
        if settles {
            cast.status = .passed
            cast.canVote = false
            cast.stats.closedAt = .now
        }
        return cast
    }

    private static func recordComment(_ object: [String: Any]?) {
        guard let body = object?["body"] as? String else { return }
        let parent = object?["parent_comment_id"] as? String
        let id = "posted-\(postedComments.withLock { $0.count + 1 })"
        let comment = Components.Schemas.Comment(
            id: id, parentCommentId: parent,
            author: .init(
                kind: .user, id: "01890a5d-ac96-774b-bcce-b302099a8058", handle: "kaicenat", displayName: "Kai Cenat",
                photoUrl: nil, returnPrivate: false),
            replyToHandle: nil, body: body, bodyDisplay: body, isMine: true, reactions: [], reactionCount: 0,
            createdAt: .now)
        postedComments.withLock { $0.append(comment) }
    }

    private static func threadsWithPosted(
        _ samples: [Components.Schemas.CommentThread]
    ) -> [Components.Schemas.CommentThread] {
        let posted = postedComments.withLock { $0 }
        var threads = samples
        for comment in posted {
            if let parent = comment.parentCommentId,
                let index = threads.firstIndex(where: { $0.comment.id == parent })
            {
                threads[index].replies.append(comment)
            } else {
                threads.append(Components.Schemas.CommentThread(comment: comment, replies: []))
            }
        }
        return threads
    }

    private static func assetReply(tail: [String], query: [String: String], script: SampleAPIScript) -> Reply {
        let chartOnly = script.mode == .chartUnavailable && tail.last == "chart"
        if script.mode == .assetsUnavailable || chartOnly {
            return problem(503, "unavailable", "Stocks can't be read right now.")
        }
        switch tail.count {
        case 0:
            return json(
                assetList(
                    query: query, empty: script.mode == .empty, paused: script.includesPausedStock, script: script))
        case 1:
            if tail[0] == "quotes" {
                let wanted = Set((query["symbols"] ?? "").split(separator: ",").map(String.init))
                let all = assetList(
                    query: [:], empty: script.mode == .empty, paused: script.includesPausedStock, script: script)
                let quoted = all.assets.filter { wanted.contains($0.symbol) }
                return json(Components.Schemas.AssetList(assets: quoted, nextCursor: nil))
            }
            if let detail = script.assets[tail[0]] { return json(detail) }
            let listed = script.catalog.first { $0.symbol == tail[0] }
            return json(listed.map(Components.Schemas.AssetDetail.init(listing:)) ?? script.asset)
        case 2 where tail[1] == "chart":
            return json(
                chartReply(script.chart, query: query, candleCount: script.candleCount, sparse: script.sparseCandles))
        default:
            return unhandled()
        }
    }

    private static func chartReply(
        _ base: Components.Schemas.AssetChart, query: [String: String], candleCount: Int, sparse: Bool
    ) -> Components.Schemas.AssetChart {
        let range = query["range"].flatMap(Components.Schemas.AssetChart.RangePayload.init(rawValue:)) ?? base.range
        let interval =
            query["interval"].flatMap(Components.Schemas.AssetChart.IntervalPayload.init(rawValue:))
            ?? Self.defaultInterval(range)
        if query["before"] != nil {
            return .init(
                range: range, interval: interval, bucketSeconds: base.bucketSeconds, points: [], empty: true,
                attribution: base.attribution, nextBefore: nil)
        }
        if base == .candles { return .candles(range: range, interval: interval, count: candleCount, sparse: sparse) }
        var echoed = base
        echoed.range = range
        echoed.interval = interval
        return echoed
    }

    private static func defaultInterval(
        _ range: Components.Schemas.AssetChart.RangePayload
    ) -> Components.Schemas.AssetChart.IntervalPayload {
        switch range {
        case ._1h: ._1m
        case ._1d: ._5m
        case ._1w, ._1m, ._3m: ._1h
        case ._6m, ._1y, .all: ._1d
        }
    }

    private static func assetList(
        query: [String: String], empty: Bool, paused: Bool = false, script: SampleAPIScript
    ) -> Components.Schemas.AssetList {
        if empty { return .init(assets: [], nextCursor: nil) }
        let catalog: [Components.Schemas.AssetSummary] =
            script.catalog.isEmpty
            ? (paused ? [.paused, .googl, .spaceX, .unpriced] : [.googl, .spaceX, .unpriced]) : script.catalog
        if let text = query["q"], !text.isEmpty {
            let matches = catalog.filter {
                $0.symbol.localizedCaseInsensitiveContains(text)
                    || $0.displayName.localizedCaseInsensitiveContains(text)
            }
            return .init(assets: matches, nextCursor: nil)
        }
        switch query["filter"] {
        case "popular" where !script.catalog.isEmpty: return .init(assets: catalog, nextCursor: nil)
        case "popular": return paused ? .init(assets: [.paused, .googl], nextCursor: nil) : .popularSample
        case "pre_ipo" where !script.catalog.isEmpty:
            return .init(assets: catalog.filter { $0.kind == .preIpo }, nextCursor: nil)
        case "pre_ipo": return .preIpoSample
        default: return .init(assets: catalog, nextCursor: nil)
        }
    }

    private static func myCabal(
        id: String, name: String = "QA pot", _ script: SampleAPIScript
    ) -> Components.Schemas.MyCabal {
        Components.Schemas.MyCabal(
            id: id, name: name, pictureUrl: script.pictureURL,
            status: "active", role: script.role ?? "member", canVote: true,
            memberCount: 3,
            joinedAt: Date(timeIntervalSince1970: 1_790_000_000), pendingRequestCount: 0,
            unreadCount: script.unreadCount)
    }

    private static func proposeReply(
        id: String, tail: [String], method: String, query: [String: String], script: SampleAPIScript
    ) -> Reply? {
        if tail == ["proposals", "preview"] {
            if script.mode == .potUnavailable, query["usdc_micros"] == nil {
                return problem(503, "unavailable", "The cash can't be read right now.")
            }
            return json(Components.Schemas.TradePreview.proposalPreviewClean)
        }
        guard tail == ["proposals"], method == "POST" else { return nil }
        var created = Components.Schemas.ProposalDetail.sample()
        created.cabalId = id
        var reply = json(created)
        reply.status = 201
        return reply
    }

    private static func cabalRead(id: String, script: SampleAPIScript) -> Components.Schemas.Cabal {
        var cabal = Components.Schemas.Cabal.sampleWithMembers(role: script.role)
        cabal.id = id
        cabal.pictureUrl = script.pictureURL
        if let invite = script.invites.first(where: { $0.cabal.id == id }) {
            cabal.myAccessRequest = .init(id: invite.requestId, direction: "invite", status: "pending")
        }
        if let request = script.accessRequest {
            cabal.myAccessRequest = .init(id: "sample-request", direction: request.direction, status: request.status)
        }
        if let joinMode = script.joinMode { cabal.rules.joinMode = joinMode }
        if id == CabalsTabSampleData.createdCabalID, let name = createdName.withLock({ $0 }) { cabal.name = name }
        script.cabalEdit?(&cabal)
        return cabal
    }

    private static func membersReply(
        id: String, tail: [String], method: String, query: [String: String], script: SampleAPIScript
    ) -> Reply? {
        guard method == "GET", tail == ["members"] else { return nil }
        if let all = script.memberPage {
            let start = query["cursor"].flatMap(Int.init) ?? 0
            let end = min(all.items.count, start + (query["limit"].flatMap(Int.init) ?? 50))
            return json(
                Components.Schemas.CabalMemberPage(
                    items: Array(all.items[start..<end]), nextCursor: end < all.items.count ? String(end) : nil,
                    totals: all.totals))
        }
        let members = cabalRead(id: id, script: script).members
        return json(Components.Schemas.CabalMemberPage.sample(members: members))
    }

    private static func votesReply(_ proposal: Components.Schemas.ProposalDetail) -> Reply {
        let members = Components.Schemas.Cabal.sampleWithMembers(role: "member").members
        let items = proposal.voters.map { voter in
            let member = members.first { $0.userId == voter.userId }
            return Components.Schemas.ProposalVoteItem(
                userId: voter.userId, voted: voter.choice != nil, handle: member?.handle,
                displayName: member?.displayName ?? "Member", photoUrl: member?.photoUrl,
                choice: voter.choice.flatMap { .init(rawValue: $0.rawValue) }, castAt: voter.castAt)
        }
        return json(Components.Schemas.ProposalVotePage(items: items, nextCursor: nil))
    }

    private static func proposals(isClosed: Bool, script: SampleAPIScript) -> Components.Schemas.ProposalList {
        let empty = script.mode == .empty
        if isClosed { return .init(proposals: empty ? [] : script.cabalTrades, nextCursor: nil) }
        var proposal = script.openProposal ?? .sample(status: script.proposalStatus)
        proposal.canVote = script.viewerCanVote
        return .init(proposals: empty || script.hidesProposals ? [] : [proposal], nextCursor: nil)
    }

    private static func valueHistory(
        id: String, isEmpty: Bool, script: SampleAPIScript
    ) -> Components.Schemas.CabalValueHistory {
        if isEmpty { return .init(cabalId: id, range: ._1d, points: [], pricesAsOf: nil) }
        if let history = script.valueHistory { return history }
        var history = Components.Schemas.CabalValueHistory.sampleCurve(cabalID: id)
        guard let base = history.points.first?.valueMicros, base > 0 else { return history }
        history.points = history.points.map { point in
            var point = point
            point.navPerShareMicros = 1_000_000 * point.valueMicros / base
            return point
        }
        return history
    }

    private static func cabalReply(
        id: String, tail: [String], method: String, range: String?, filter: String?, script: SampleAPIScript
    ) -> Reply {
        let empty = script.mode == .empty
        switch tail.first {
        case nil:
            return json(cabalRead(id: id, script: script))
        case "pot":
            return potReply(id: id, script: script)
        case "proposals":
            return json(proposals(isClosed: filter == "closed", script: script))
        case "activity":
            return json(empty ? Components.Schemas.CabalActivityPage.sampleEmpty : .sampleFirst)
        case "leaderboard":
            return json(Components.Schemas.LeaderboardPage.samplePeople(count: empty ? 0 : 3))
        case "value-history":
            return json(valueHistory(id: id, isEmpty: empty || range == "1D", script: script))
        case "cashouts" where tail.last == "preview":
            return json(script.cashOut)
        case "access-requests":
            return json(script.accessRequests)
        case "messages", "chat":
            return chatReply(tail: tail, method: method, empty: empty)
        case "invites":
            return raw("[]")
        case "picture":
            var cabal = Components.Schemas.Cabal.sampleWithMembers(role: script.role)
            cabal.id = id
            cabal.pictureUrl = nil
            return json(cabal)
        default:
            return unhandled()
        }
    }

    private static func chatReply(tail: [String], method: String, empty: Bool) -> Reply {
        switch tail.last {
        case "thread":
            return json(Components.Schemas.ChatThread(parent: sampleChatMessage, replies: []))
        case "seen" where method == "POST":
            return json(Components.Schemas.ChatSeenMark(lastSeenAt: Date(timeIntervalSinceNow: 0)))
        case "seen":
            return json(Components.Schemas.ChatSeenBy(count: 0, members: []))
        case "pins":
            return json(
                Components.Schemas.ChatPins(
                    messages: empty ? [] : [samplePinnedRules, sampleChatMessage].map(pinnedByChristelle)))
        default:
            guard tail.first == "messages" else { return unhandled() }
            return json(Components.Schemas.ChatChannelPage(messages: empty ? [] : [sampleChatMessage]))
        }
    }

    private static func socialReply(path: String, script: SampleAPIScript) -> Reply? {
        switch path {
        case "/v1/users":
            return json(Components.Schemas.UserSearchResult(users: script.foundPeople))
        case "/v1/cabals":
            return json(Components.Schemas.CabalSearchPage(items: script.foundCabals, nextCursor: nil))
        case "/v1/me/blocks":
            return json(Components.Schemas.BlockedUsers(users: [], nextCursor: nil))
        case "/v1/realtime/token":
            return json(
                Components.Schemas.RealtimeTokenRequest(
                    keyName: "sample.key", clientId: "sample-viewer", capability: "{}",
                    timestamp: 0, ttl: 300_000, nonce: "sample", mac: "sample"))
        default:
            return nil
        }
    }

    private static func pinnedByChristelle(_ message: Components.Schemas.ChatMessage) -> Components.Schemas.ChatMessage
    {
        var pinned = message
        pinned.pinnedBy = .init(id: "sample-christelle", handle: "christelle", displayName: "Christelle", photoUrl: nil)
        return pinned
    }

    private static var samplePinnedRules: Components.Schemas.ChatMessage {
        Components.Schemas.ChatMessage(
            id: "sample-pinned-rules", kind: .user,
            author: .init(id: "sample-christelle", handle: "christelle", displayName: "Christelle", photoUrl: nil),
            body: "5 of 8 to pass, 6 hour votes, max 2 open proposals at once",
            createdAt: Date(timeIntervalSinceNow: -86_400), alsoInChannel: false, replyCount: 0, lastRepliers: [],
            deleted: false, reactions: [], reactionCount: 0)
    }

    private static var sampleChatMessage: Components.Schemas.ChatMessage {
        Components.Schemas.ChatMessage(
            id: "sample-message", kind: .user,
            author: .init(id: "sample-author", handle: "alex", displayName: "Alex", photoUrl: nil),
            body: "What\u{2019}s everyone watching this week?",
            createdAt: Date(timeIntervalSinceNow: -720), alsoInChannel: false, replyCount: 0, lastRepliers: [],
            deleted: false, reactions: [], reactionCount: 0)
    }
}

private nonisolated enum WorstCase {
    private static let people = ["Aleksandra Wiśniewska-Kowalczyk", "Jo", "Nguyễn Thị Minh Khai 🚀"]
    private static let handles = ["aleksandra_wisniewsk", "jo", "bartholomew_fitzger"]
    private static let cabals = ["Northwind Long-Term Value Compounders", "AC", "Diamond Hands Retirement Fund 2027"]
    private static let assets = ["Taiwan Semiconductor Manufacturing Co.", "Meta Platforms, Inc. Class A Common Stock"]
    private static let personKeys: Set = ["display_name", "proposer_name", "actor_name", "author_name"]
    private static let countKeys: Set = [
        "member_count", "reply_count", "reaction_count", "following_count", "follower_count", "fund_count",
        "cabal_count", "comment_count",
    ]
    private static let unscaled = ["price", "open", "high", "low", "close", "sparkline", "nav", "min", "year"]

    static func rewrite(_ body: Data) -> Data {
        guard let object = try? JSONSerialization.jsonObject(with: body) else { return body }
        var row = 0
        let rewritten = rewrite(object, row: &row)
        return (try? JSONSerialization.data(withJSONObject: rewritten)) ?? body
    }

    private static func rewrite(_ value: Any, row: inout Int) -> Any {
        if let list = value as? [Any] { return list.map { rewrite($0, row: &row) } }
        guard var object = value as? [String: Any] else { return value }
        row += 1
        for (key, field) in object {
            object[key] = rewrite(key: key, field, in: object, row: row) ?? rewrite(field, row: &row)
        }
        return object
    }

    private static func rewrite(key: String, _ field: Any, in object: [String: Any], row: Int) -> Any? {
        let pick = { (pool: [String]) in pool[row % pool.count] }
        let isAsset = object["symbol"] != nil
        switch key {
        case _ where field is String && isAsset && ["name", "display_name", "asset_name"].contains(key):
            return pick(assets)
        case _ where field is String && personKeys.contains(key): return pick(people)
        case "handle" where field is String: return pick(handles)
        case "cabal_name" where field is String: return pick(cabals)
        case "asset_name" where field is String: return pick(assets)
        case "name" where field is String && object["id"] != nil: return pick(cabals)
        case _ where countKeys.contains(key): return (field as? Int).map { $0 == 0 ? 0 : 1_284 + row }
        case _ where key.hasSuffix("_micros") && !unscaled.contains(where: key.contains):
            let scaled = { (micros: Int64) in micros.magnitude < 1_000_000_000_000 ? micros * 2_469 : micros }
            if let micros = field as? Int64 { return scaled(micros) }
            if let text = field as? String, let micros = Int64(text) { return String(scaled(micros)) }
            return nil
        default: return nil
        }
    }
}
#endif
