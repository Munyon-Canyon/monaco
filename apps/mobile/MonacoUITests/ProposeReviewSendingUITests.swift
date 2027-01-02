import XCTest

nonisolated final class ProposeReviewSendingUITests: XCTestCase {
    nonisolated override func setUpWithError() throws {
        continueAfterFailure = false
    }

    @MainActor
    private func launch(_ scenario: String) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-MonacoProposeSample", scenario]
        app.launch()
        return app
    }

    @MainActor
    private func element(_ app: XCUIApplication, _ identifier: String) -> XCUIElement {
        app.descendants(matching: .any).matching(identifier: identifier).firstMatch
    }

    @MainActor
    private func waitForSending(_ app: XCUIApplication) {
        let send = element(app, "propose-review-send")
        let sending = NSPredicate(format: "label CONTAINS 'Sending'")
        let started = XCTNSPredicateExpectation(predicate: sending, object: send)
        XCTAssertEqual(XCTWaiter().wait(for: [started], timeout: 10), .completed, "the send never started")
    }

    @MainActor
    func testBackIsGoneAndSendIsDisabledWhileSending() throws {
        let app = launch("reviewSubmitting")
        XCTAssertTrue(element(app, "propose-review-send").waitForExistence(timeout: 30), "the why page never drew")
        waitForSending(app)
        XCTAssertFalse(element(app, "propose-review-send").isEnabled, "Send stayed active while sending")
        XCTAssertFalse(app.navigationBars.buttons["Back"].exists, "Back stayed while sending")
    }
}
