import MonacoCore
import XCTest

@MainActor
final class CabalTabTests: XCTestCase {
    func testASelectionStartsOnTheRoutesTabAndKeepsTheLastPick() async {
        let selection = CabalTabSelection(.about)
        XCTAssertEqual(selection.tab, .about)
        selection.tab = .chat
        XCTAssertEqual(selection.tab, .chat)
    }

    func testACabalOpensOnItsMoneyAndTheTabsRunPortfolioChatAbout() async {
        XCTAssertEqual(CabalTabSelection().tab, .portfolio)
        XCTAssertEqual(CabalTab.shown(isReadOnly: false).map(\.title), ["Portfolio", "Chat", "About"])
    }

    func testAReadOnlyCabalHasNoChat() async {
        XCTAssertEqual(CabalTab.shown(isReadOnly: true), [.portfolio, .about])
        XCTAssertEqual(CabalTab.chat.resolved(isReadOnly: true), .portfolio)
        XCTAssertEqual(CabalTab.about.resolved(isReadOnly: true), .about)
        XCTAssertEqual(CabalTab.chat.resolved(isReadOnly: false), .chat)
    }
}
