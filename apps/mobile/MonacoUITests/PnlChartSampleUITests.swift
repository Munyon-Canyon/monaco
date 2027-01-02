import XCTest

nonisolated final class PnlChartSampleUITests: XCTestCase {
    nonisolated override func setUpWithError() throws {
        continueAfterFailure = false
    }

    @MainActor
    private func launch(_ flag: String, _ scenario: String) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = [flag, scenario, "-MonacoScrubHolds"]
        app.launch()
        return app
    }

    @MainActor
    private func element(_ app: XCUIApplication, _ identifier: String) -> XCUIElement {
        app.descendants(matching: .any).matching(identifier: identifier).firstMatch
    }

    @MainActor
    private func attach(_ app: XCUIApplication, _ name: String) {
        let attachment = XCTAttachment(screenshot: app.screenshot())
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
    }

    @MainActor
    private func bringIntoView(_ app: XCUIApplication, _ chart: XCUIElement) {
        var swipes = 0
        while !chart.isHittable && swipes < 8 {
            app.swipeUp()
            swipes += 1
        }
    }

    @MainActor
    private func holdMovesTheFigure(_ app: XCUIApplication, chartID: String, prefix: String) {
        let chart = element(app, chartID)
        XCTAssertTrue(chart.waitForExistence(timeout: 30), "no \(chartID)")
        bringIntoView(app, chart)
        _ = XCTWaiter().wait(for: [XCTestExpectation()], timeout: 1.5)
        let resting = chart.value as? String

        let start = chart.coordinate(withNormalizedOffset: CGVector(dx: 0.55, dy: 0.5))
        let end = chart.coordinate(withNormalizedOffset: CGVector(dx: 0.45, dy: 0.5))
        start.press(forDuration: 0.7, thenDragTo: end)
        attach(app, "\(prefix)-held")
        XCTAssertNotEqual(chart.value as? String, resting, "\(prefix): holding the chart did not move its figure")
    }

    @MainActor
    func testHoldingTheHomeChartMovesItsFigure() throws {
        let app = launch("-MonacoHomeSample", "fReady")
        holdMovesTheFigure(app, chartID: "home-pnl-chart", prefix: "pnl-home")
        XCTAssertTrue(element(app, "home-side-portfolio").isSelected, "holding the chart turned Home to the feed")
    }

    @MainActor
    func testHomePageStillScrollsWhenSwipingOnTheChart() throws {
        let app = launch("-MonacoHomeSample", "fReady")
        let chart = element(app, "home-pnl-chart")
        XCTAssertTrue(chart.waitForExistence(timeout: 30), "no chart")
        let before = chart.frame.minY

        chart.swipeUp()

        XCTAssertLessThan(chart.frame.minY, before - 20, "a vertical swipe on the chart did not scroll the page")
    }

    @MainActor
    func testHoldingTheTreasuryChartMovesItsFigure() throws {
        let app = launch("-MonacoGroupDetailSample", "fTreasury")
        holdMovesTheFigure(app, chartID: "cabal-treasury-chart", prefix: "pnl-cabal")
    }
}
