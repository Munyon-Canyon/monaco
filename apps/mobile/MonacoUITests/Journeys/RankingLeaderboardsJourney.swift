import XCTest

enum RankingLeaderboardsJourney {
    static let id = "ranking/leaderboards"
    static let version = 10

    static func recorder() -> JourneyRecorder {
        JourneyRecorder(journey: id, version: version)
    }

    static func waitUntil(_ timeout: TimeInterval, _ condition: () -> Bool) -> Bool {
        FirstRunJourney.waitUntil(timeout, condition)
    }

    static func chip(_ app: XCUIApplication, _ title: String) -> XCUIElement {
        app.element("leaderboard-tab-\(title)")
    }

    static func openPage(_ app: XCUIApplication, step: String) {
        app.tab("Cabals").tap()
        app.popToRoot()
        let link = app.element("cabals-top-leaderboard")
        app.scrollIntoReach(link)
        XCTAssertTrue(link.waitForExistence(timeout: 15), "\(step): no cabals-top-leaderboard on Cabals within 15 s")
        link.tap()
        XCTAssertTrue(
            app.element("leaderboard-page").waitForExistence(timeout: 15),
            "\(step): the Leaderboard link did not open leaderboard-page")
    }

    static func open(_ app: XCUIApplication, board: String, step: String) {
        openPage(app, step: step)
        let chip = chip(app, board)
        XCTAssertTrue(chip.waitForExistence(timeout: 10), "\(step): no \(board) chip")
        chip.tap()
        XCTAssertTrue(waitUntil(15) { chip.isSelected }, "\(step): the \(board) chip did not become selected")
    }

    static func showsResults(_ app: XCUIApplication, step: String) {
        let rows = app.descendants(matching: .any).matching(
            NSPredicate(format: "identifier BEGINSWITH 'leaderboard-row-'"))
        let empty = app.element("leaderboard-empty")
        XCTAssertTrue(
            waitUntil(15) { rows.count > 0 || empty.exists }, "\(step): neither a row nor the empty state in 15 s")
        XCTAssertTrue(
            rows.allElementsBoundByIndex.allSatisfy { $0.label.contains("percent") && !$0.label.contains(" right") },
            "\(step): a row does not read a percent; rows read \(rows.allElementsBoundByIndex.map(\.label))")
    }

    static func cabals(_ app: XCUIApplication, recorder: JourneyRecorder) {
        recorder.step("S1.1", "the Cabals tab opens the Leaderboard on Cabals this month") {
            openPage(app, step: "S1.1")
            XCTAssertTrue(chip(app, "Cabals").waitForExistence(timeout: 10), "S1.1: no Cabals chip")
            XCTAssertTrue(chip(app, "Cabals").isSelected, "S1.1: Cabals is not the selected chip")
            XCTAssertTrue(
                app.element("leaderboard-period").label.contains("Month"), "S1.1: the period does not read Month")
        }
        recorder.step("S1.2", "each cabal reads its dollars and percent") {
            showsResults(app, step: "S1.2")
        }
        recorder.step("S1.3", "pick another period") {
            app.element("leaderboard-period").tap()
            let week = app.buttons["Week"].firstMatch
            XCTAssertTrue(week.waitForExistence(timeout: 10), "S1.3: the period menu has no Week")
            week.tap()
            XCTAssertTrue(
                waitUntil(10) { app.element("leaderboard-period").label.contains("Week") },
                "S1.3: the period does not read Week")
            showsResults(app, step: "S1.3")
        }
    }

    static func people(_ app: XCUIApplication, recorder: JourneyRecorder) {
        recorder.step("S2.1", "People reads dollars and percent") {
            open(app, board: "People", step: "S2.1")
            showsResults(app, step: "S2.1")
        }
    }

    static func friends(_ app: XCUIApplication, recorder: JourneyRecorder) {
        recorder.step("S3.1", "Friends with no follows is empty") {
            open(app, board: "Friends", step: "S3.1")
            XCTAssertTrue(
                app.element("leaderboard-empty").waitForExistence(timeout: 15),
                "S3.1: Friends with no follows does not show leaderboard-empty within 15 s")
        }
    }
}
