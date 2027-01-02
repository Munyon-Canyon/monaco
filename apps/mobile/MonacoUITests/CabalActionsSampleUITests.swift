import XCTest

nonisolated final class CabalActionsSampleUITests: XCTestCase {
    nonisolated override func setUpWithError() throws {
        continueAfterFailure = false
    }

    @MainActor
    private func launch(role: String) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-cabalActionsHarness", role]
        app.launch()
        return app
    }

    @MainActor
    private func element(_ app: XCUIApplication, _ identifier: String) -> XCUIElement {
        app.descendants(matching: .any).matching(identifier: identifier).firstMatch
    }

    @MainActor
    private func screenshot(_ app: XCUIApplication, _ name: String) {
        let attachment = XCTAttachment(screenshot: app.screenshot())
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
    }

    @MainActor
    func testAVoterOpensFund() {
        let app = launch(role: "voter")
        let fund = element(app, "cabal-action-fund")
        XCTAssertTrue(fund.waitForExistence(timeout: 15), "a voter sees the action row")
        XCTAssertTrue(fund.isEnabled, "Fund is enabled for a voter")
        XCTAssertTrue(element(app, "cabal-treasury-cash-out").exists, "a member with a stake can cash out")
        screenshot(app, "cabal-actions-voter")

        fund.tap()
        let fundScreen = element(app, "amount-keypad-screen")
        XCTAssertTrue(fundScreen.waitForExistence(timeout: 10), "Fund opens the Fund this cabal screen")
        screenshot(app, "cabal-actions-cabal-action-fund")
        app.buttons["amount-keypad-close"].tap()
        XCTAssertTrue(fund.waitForExistence(timeout: 10), "closing returns to the action row")
    }

    @MainActor
    func testANonVoterCanStillFund() {
        let app = launch(role: "nonvoter")
        let fund = element(app, "cabal-action-fund")
        XCTAssertTrue(fund.waitForExistence(timeout: 15), "a non-voting member sees the action row")
        XCTAssertTrue(fund.isEnabled, "Fund stays enabled")
        screenshot(app, "cabal-actions-nonvoter")
    }

    @MainActor
    func testAnOutsiderSeesNoActionRow() {
        let app = launch(role: "outsider")
        XCTAssertTrue(app.navigationBars["QA pot"].waitForExistence(timeout: 15), "the harness is on screen")
        XCTAssertFalse(element(app, "cabal-action-fund").waitForExistence(timeout: 3), "an outsider sees no action row")
        screenshot(app, "cabal-actions-outsider")
    }
}
