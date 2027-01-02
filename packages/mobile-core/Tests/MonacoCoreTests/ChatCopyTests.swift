import Foundation
import XCTest

@testable import MonacoCore

final class ChatCopyTests: XCTestCase {
    func testTitle_usesCabalNameWithFallback() {
        XCTAssertEqual(GroupChatCopy.title(groupName: "Weekend investors"), "Weekend investors")
        XCTAssertEqual(GroupChatCopy.title(groupName: "  "), "Cabal chat")
        XCTAssertEqual(GroupChatCopy.title(groupName: nil), "Cabal chat")
    }

    func testComposerPlaceholder() {
        XCTAssertEqual(GroupChatCopy.composerPlaceholder(cabalName: nil), "Message")
        XCTAssertEqual(GroupChatCopy.composerPlaceholder(cabalName: "  "), "Message")
        XCTAssertEqual(GroupChatCopy.composerPlaceholder(cabalName: "Big Ballers"), "Message Big Ballers")
    }

    func testChatCopy_passesMainFlowAudit() {
        XCTAssertTrue(
            MainFlowCopyAudit.stringsAreClean([
                GroupChatCopy.title,
                GroupChatCopy.title(groupName: "Weekend investors"),
                GroupChatCopy.emptyTitle,
                GroupChatCopy.emptyHint,
                GroupChatCopy.composerPlaceholder(cabalName: nil),
                GroupChatCopy.loadEarlier,
                GroupChatCopy.loadFailure,
                GroupChatCopy.closed,
                GroupChatCopy.notSent,
                GroupChatCopy.deleted,
                GroupChatCopy.newMessagesPill(count: 3),
                GroupChatCopy.replies(2),
            ]))
    }
}
