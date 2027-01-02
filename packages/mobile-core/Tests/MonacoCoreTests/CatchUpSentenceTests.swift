import Foundation
import MonacoAPI
import MonacoNotify
import XCTest

final class CatchUpSentenceTests: XCTestCase {
    private let now = Components.Schemas.CatchUp.sampleNow
    private let six = Components.Schemas.CatchUp.six

    private var calendar: Calendar {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC") ?? .gmt
        calendar.locale = Locale(identifier: "en_US_POSIX")
        return calendar
    }

    private func text(_ item: Components.Schemas.CatchUpItem) -> String {
        let sentence = CatchUpSentence(item)
        return "\(sentence.name) \(sentence.rest)"
    }

    func testEachKindReadsAsOneSentence() {
        XCTAssertEqual(text(six.waiting[0]), "Mia wants to buy NVDA.")
        XCTAssertEqual(text(six.replies[0]), "Christelle mentioned you: “Still out: @Andres, Jordan?”")
        XCTAssertEqual(text(six.invites[0]), "Sam invited you to Quant Kids.")
        XCTAssertEqual(text(six.results[0]), "Degens bought META.")
        XCTAssertEqual(text(six.results[1]), "Tech Titans voted no on TSLA.")
    }

    func testAReplyQuotesTheirWordsNotYours() {
        XCTAssertEqual(text(six.replies[1]), "Mia replied: “Not with that guide it isn't.”")
        var bare = six.replies[1]
        bare.comment = nil
        XCTAssertEqual(text(bare), "Mia replied to you.")
    }

    func testAnOpenVoteNeverShowsItsSplit() {
        var item = six.waiting[0]
        item.proposal?.kind = "sell"
        XCTAssertEqual(text(item), "Mia wants to sell NVDA.")
        item.proposal?.kind = "rule"
        XCTAssertEqual(text(item), "Mia wants to change the rules.")
    }

    func testATradeThatPassedButDidNotFillNeverSaysBought() {
        var item = six.results[0]
        item.proposal?.outcome = .fillFailed
        XCTAssertEqual(text(item), "Degens voted yes on META, but it didn't go through.")
        item.proposal?.outcome = .expired
        XCTAssertEqual(text(item), "Degens ran out of time on META.")
        item.proposal?.outcome = nil
        XCTAssertEqual(text(item), "Degens finished voting on META.")
        item.proposal?.outcome = .filled
        item.proposal?.kind = "sell"
        XCTAssertEqual(text(item), "Degens sold META.")
        item.proposal?.kind = "rule"
        XCTAssertEqual(text(item), "Degens changed its rules.")
    }

    func testAClearedRowSaysWhatYouDid() {
        var vote = six.waiting[0]
        vote.clearedReason = .voted
        vote.proposal?.yourChoice = .no
        XCTAssertEqual(text(vote), "You voted no on NVDA.")
        vote.proposal?.yourChoice = nil
        XCTAssertEqual(text(vote), "You voted on NVDA.")
        vote.clearedReason = .cleared
        XCTAssertEqual(text(vote), "Mia wants to buy NVDA.")
        var reply = six.replies[1]
        reply.clearedReason = .replied
        XCTAssertEqual(text(reply), "You replied to Mia.")
        var invite = six.invites[0]
        invite.clearedReason = .joined
        XCTAssertEqual(text(invite), "You joined Quant Kids.")
        var result = six.results[0]
        result.clearedReason = .voted
        XCTAssertEqual(text(result), "Degens bought META.")
    }

    func testALongReplyIsCut() {
        var item = six.replies[1]
        item.comment?.body = String(repeating: "a", count: 200)
        XCTAssertEqual(CatchUpSentence(item).rest, "replied: “\(String(repeating: "a", count: 90))…”")
    }

    func testItemsGroupByDayNewestFirst() {
        var read = six
        read.invites[0].at = now.addingTimeInterval(-30 * 86_400)
        let groups = CatchUpScreen(read).groups(now: now, calendar: calendar)
        XCTAssertEqual(groups.map(\.period.title), ["Today", "This week", "Earlier"])
        XCTAssertEqual(groups.flatMap(\.items).count, 6)
        for group in groups {
            XCTAssertEqual(group.items.map(\.at), group.items.map(\.at).sorted(by: >))
        }
    }

    func testTimesReadAsWeekdaysAfterToday() {
        func time(_ ago: TimeInterval) -> String {
            CatchUpCopy.rowTime(now.addingTimeInterval(-ago), now: now, calendar: calendar)
        }
        XCTAssertEqual(time(20 * 60), "20m")
        XCTAssertEqual(
            time(3 * 86_400),
            calendar.shortWeekdaySymbols[
                calendar.component(.weekday, from: now.addingTimeInterval(-3 * 86_400)) - 1])
        XCTAssertFalse(time(30 * 86_400).hasSuffix("d"))
    }
}
