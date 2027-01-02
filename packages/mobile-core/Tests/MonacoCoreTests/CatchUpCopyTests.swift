import Foundation
import MonacoAPI
import MonacoNotify
import XCTest

final class CatchUpCopyTests: XCTestCase {
    private typealias Copy = CatchUpCopy
    private let now = Components.Schemas.CatchUp.sampleNow
    private let six = Components.Schemas.CatchUp.six

    private var calendar: Calendar {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC") ?? .gmt
        calendar.locale = Locale(identifier: "en_US_POSIX")
        return calendar
    }

    func testJoinedToast() {
        XCTAssertEqual(Copy.joinedToast("Quant Kids"), "You're in Quant Kids.")
    }

    func testWaitingRow() throws {
        let item = try XCTUnwrap(six.waiting.first)
        XCTAssertEqual(Copy.rowTitle(item), "Buy NVDA · $400")
        XCTAssertEqual(Copy.subtitle(item, now: now), "AC Capital · 5 of 8 voted · 6 replies · 4h")
    }

    func testWaitingSubtitleReplyAndTimeForms() throws {
        var item = try XCTUnwrap(six.waiting.first)
        func line() -> String { Copy.waitingSubtitle(item, now: now) }
        let expires = try XCTUnwrap(item.proposal).expiresAt
        item.proposal?.replyCount = 0
        XCTAssertEqual(line(), "AC Capital · 5 of 8 voted · 4h")
        item.proposal?.replyCount = 1
        XCTAssertEqual(line(), "AC Capital · 5 of 8 voted · 1 reply · 4h")
        item.proposal?.replyCount = 6
        item.proposal?.expiresAt = now.addingTimeInterval(25 * 60)
        XCTAssertEqual(line(), "AC Capital · 5 of 8 voted · 6 replies · 25m")
        item.proposal?.expiresAt = now.addingTimeInterval(20)
        XCTAssertEqual(line(), "AC Capital · 5 of 8 voted · 6 replies · 1m")
        item.proposal?.expiresAt = now.addingTimeInterval(3 * 86_400)
        XCTAssertEqual(line(), "AC Capital · 5 of 8 voted · 6 replies · 3d")
        item.proposal?.expiresAt = now.addingTimeInterval(-5)
        XCTAssertEqual(line(), "AC Capital · 5 of 8 voted · 6 replies · voting closed")
        item.proposal?.expiresAt = expires
        item.cabal = nil
        XCTAssertEqual(line(), "5 of 8 voted · 6 replies · 4h")
        item.cabal = .init(id: "c", name: "", pictureUrl: nil)
        XCTAssertEqual(line(), "5 of 8 voted · 6 replies · 4h")
    }

    func testFilledResultNeverSaysFilled() throws {
        var item = try XCTUnwrap(six.results.first)
        item.proposal?.outcome = .filled
        item.proposal?.filled = true
        item.proposal?.yourChoice = nil
        XCTAssertEqual(Copy.subtitle(item, now: now), "Degens")
        item.proposal?.yourChoice = .yes
        XCTAssertEqual(Copy.subtitle(item, now: now), "Degens · you said yes")
    }

    func testDollars() {
        XCTAssertEqual(Copy.dollars(micros: 1_234_500_000), "$1,234.50")
        XCTAssertEqual(Copy.dollars(micros: 1_050_000), "$1.05")
    }

    func testMentionAndReplyRows() throws {
        let mention = try XCTUnwrap(six.replies.first)
        XCTAssertEqual(Copy.rowTitle(mention), "Christelle mentioned you")
        XCTAssertEqual(Copy.subtitle(mention, now: now), "AC Capital · Buy NVDA")
        XCTAssertEqual(Copy.quote(mention)?.author, "Christelle")
        XCTAssertEqual(Copy.quote(mention)?.text, "Still out: @Andres, Jordan?")
        let reply = try XCTUnwrap(six.replies.last)
        XCTAssertEqual(Copy.rowTitle(reply), "Mia replied to you")
        XCTAssertEqual(Copy.subtitle(reply, now: now), "Tech Titans · Sell TSLA")
        XCTAssertEqual(Copy.quote(reply)?.author, "You")
    }

    func testPostReplyAndNoQuote() {
        let post = Components.Schemas.CatchUpItem(
            key: "chat:1", kind: .reply, unread: true, at: now,
            cabal: .init(id: "c", name: "Tech Titans", pictureUrl: nil),
            post: .init(feedItemId: "f", kind: "trade", label: "sale", actorName: "Logan"))
        XCTAssertEqual(Copy.subtitle(post, now: now), "Tech Titans · Logan's sale")
        XCTAssertNil(Copy.quote(post))
        XCTAssertEqual(Copy.rowTitle(post), "Someone replied to you")
        let anonymous = Components.Schemas.CatchUpItem(
            key: "chat:2", kind: .reply, unread: true, at: now,
            post: .init(feedItemId: "f", kind: "trade", label: "sale", actorName: ""))
        XCTAssertEqual(Copy.subtitle(anonymous, now: now), "sale")
        let bare = Components.Schemas.CatchUpItem(key: "chat:3", kind: .reply, unread: true, at: now)
        XCTAssertEqual(Copy.subtitle(bare, now: now), "")
    }

    func testInviteRow() throws {
        let invite = try XCTUnwrap(six.invites.first)
        XCTAssertEqual(Copy.rowTitle(invite), "Sam invited you to Quant Kids")
        XCTAssertEqual(Copy.subtitle(invite, now: now), "5 members · holds OpenAI")
        let bare = Components.Schemas.CatchUpItem(
            key: "invite:2", kind: .invite, unread: true, at: now,
            invite: .init(id: "i", memberCount: 1, topHoldingName: nil))
        XCTAssertEqual(Copy.subtitle(bare, now: now), "1 member")
        let none = Components.Schemas.CatchUpItem(key: "invite:3", kind: .invite, unread: true, at: now)
        XCTAssertEqual(Copy.subtitle(none, now: now), "")
        XCTAssertEqual(Copy.rowTitle(none), "Someone invited you to a cabal")
    }

    func testResultRows() throws {
        let passed = try XCTUnwrap(six.results.first)
        XCTAssertEqual(Copy.rowTitle(passed), "Buy META passed 4–1")
        XCTAssertEqual(Copy.subtitle(passed, now: now), "Degens · you said yes")
        let failed = try XCTUnwrap(six.results.last)
        XCTAssertEqual(Copy.rowTitle(failed), "Sell TSLA failed 2–2")
        XCTAssertEqual(Copy.subtitle(failed, now: now), "Tech Titans · you said no")
        let expired = Components.Schemas.CatchUpProposal(
            id: "p", kind: "buy", symbol: "SpaceXx", assetName: "SpaceX", assetLogoUrl: nil, usdcMicros: nil,
            tokenAmount: nil, proposer: .init(id: "u", name: "A", photoUrl: nil), createdAt: now, expiresAt: now,
            status: "closed", yes: 2, no: 0, voted: 2, eligible: 5, replyCount: 0, outcome: .expired)
        XCTAssertEqual(Copy.resultTitle(expired), "Buy SpaceX closed 2–0")
        var fillFailed = expired
        fillFailed.outcome = .fillFailed
        fillFailed.yes = 4
        fillFailed.no = 1
        XCTAssertEqual(Copy.resultTitle(fillFailed), "Buy SpaceX passed 4–1 · didn't go through")
        let rule = Components.Schemas.CatchUpItem(key: "proposal:r", kind: .result, unread: false, at: now)
        XCTAssertEqual(Copy.subtitle(rule, now: now), "")
        XCTAssertEqual(Copy.rowTitle(rule), "")
        XCTAssertEqual(Copy.subtitle(rule.withKind(.waitingVote), now: now), "")
    }

    func testRuleProposalTitle() {
        let rule = Components.Schemas.CatchUpProposal(
            id: "p", kind: "rule", symbol: "", assetName: "", assetLogoUrl: nil, usdcMicros: nil, tokenAmount: nil,
            proposer: .init(id: "u", name: "A", photoUrl: nil), createdAt: now, expiresAt: now, status: "open",
            yes: 0, no: 0, voted: 0, eligible: 1, replyCount: 0)
        XCTAssertEqual(Copy.proposalTitle(rule), "Rule change")
        XCTAssertEqual(Copy.waitingTitle(rule), "Rule change")
    }

    func testRelativeTimes() {
        func text(_ ago: TimeInterval) -> String {
            Copy.relativeTime(now.addingTimeInterval(-ago), now: now, calendar: calendar)
        }
        XCTAssertEqual(text(10), "now")
        XCTAssertEqual(text(20 * 60), "20m")
        XCTAssertEqual(text(5 * 3_600), "5h")
        XCTAssertEqual(text(3 * 86_400), "3d")
        let old = Date(timeIntervalSince1970: 1_760_227_200)
        XCTAssertEqual(Copy.relativeTime(old, now: now, calendar: calendar), "Oct 12")
    }

    private func cabals(_ count: Int) -> [Components.Schemas.CatchUpCabal] {
        Array(Components.Schemas.CatchUp.caughtUp.cabals.prefix(count))
            + (count > 3 ? [Components.Schemas.CatchUpCabal(id: "x", name: "Quant Kids", pictureUrl: nil)] : [])
    }

    func testCaughtUpLineNamesTheCabals() {
        let tail = "waits on you. The next vote lands here first."
        XCTAssertEqual(Copy.caughtUpLine(cabals: cabals(0)), "When a cabal you're in votes, it lands here first.")
        XCTAssertEqual(Copy.caughtUpLine(cabals: cabals(1)), "Nothing in AC Capital \(tail)")
        XCTAssertEqual(Copy.caughtUpLine(cabals: cabals(2)), "Nothing in AC Capital or Tech Titans \(tail)")
        XCTAssertEqual(
            Copy.caughtUpLine(cabals: cabals(3)), "Nothing in AC Capital, Tech Titans or Degens \(tail)")
        XCTAssertEqual(Copy.caughtUpLine(cabals: cabals(4)), "Nothing in your cabals \(tail)")
    }

    func testAccessibilityLabelReadsTheRow() throws {
        let mention = six.replies[0]
        XCTAssertEqual(
            Copy.accessibilityLabel(mention, now: now, calendar: calendar),
            "Christelle mentioned you: “Still out, at Andres, Jordan?” AC Capital, Buy NVDA. 20 minutes ago, unread.")
        let reply = six.replies[1]
        XCTAssertEqual(
            Copy.accessibilityLabel(reply, now: now, calendar: calendar),
            "Mia replied: “Not with that guide it isn't.” Tech Titans, Sell TSLA. 3 days ago.")
        let waiting = six.waiting[0]
        XCTAssertEqual(
            Copy.accessibilityLabel(waiting, now: now, calendar: calendar),
            "Mia wants to buy NVDA. AC Capital · 5 of 8 voted · 6 replies · 4h. 1 hour ago, unread.")
    }

    func testSpokenTime() {
        XCTAssertEqual(Copy.spokenTime(now, now: now, calendar: calendar), "just now")
        XCTAssertEqual(Copy.spokenTime(now.addingTimeInterval(-60), now: now, calendar: calendar), "1 minute ago")
        XCTAssertEqual(Copy.spokenTime(now.addingTimeInterval(-7_200), now: now, calendar: calendar), "2 hours ago")
        XCTAssertEqual(Copy.spokenTime(now.addingTimeInterval(-86_400), now: now, calendar: calendar), "1 day ago")
        let old = now.addingTimeInterval(-30 * 86_400)
        XCTAssertFalse(Copy.spokenTime(old, now: now, calendar: calendar).contains("ago"))
    }
}

extension Components.Schemas.CatchUpItem {
    fileprivate func withKind(_ kind: Components.Schemas.CatchUpItem.KindPayload) -> Self {
        .init(key: key, kind: kind, unread: unread, at: at)
    }
}
