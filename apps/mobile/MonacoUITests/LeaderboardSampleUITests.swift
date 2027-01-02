import XCTest

nonisolated final class LeaderboardSampleUITests: XCTestCase {
    nonisolated override func setUpWithError() throws {
        continueAfterFailure = false
    }

    private func element(_ app: XCUIApplication, _ identifier: String) -> XCUIElement {
        app.descendants(matching: .any).matching(identifier: identifier).firstMatch
    }

    @MainActor
    private func launch(_ scenario: String) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-MonacoLeaderboardSample", scenario]
        app.launch()
        XCTAssertTrue(element(app, "leaderboard-period").waitForExistence(timeout: 10), "the board shows")
        return app
    }

    @MainActor
    func testThePeriodMenuChangesTheBoard() {
        let app = launch("people")
        element(app, "leaderboard-period").tap()
        let week = app.buttons["Week"].firstMatch
        XCTAssertTrue(week.waitForExistence(timeout: 5), "the menu offers Week")
        week.tap()
        XCTAssertTrue(
            element(app, "leaderboard-period").wait(for: \.label, toEqual: "Leaderboard period, Week", timeout: 5),
            "the pill reads the new period")
    }

    @MainActor
    func testAViewerOutsideTheRowsIsDockedAboveTheTabBar() {
        let app = launch("peopleDocked")
        let docked = element(app, "leaderboard-docked")
        XCTAssertTrue(docked.waitForExistence(timeout: 10), "the viewer's place shows")
        XCTAssertLessThanOrEqual(
            docked.frame.maxY, app.buttons["tab-home"].frame.minY, "the docked row ends above the tab bar")
    }
}
