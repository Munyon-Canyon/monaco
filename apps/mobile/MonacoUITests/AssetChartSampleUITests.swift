import XCTest

private struct FrameReport: Decodable {
    let frames: Int
    let dropped: Int
    let hitches: Int
    let worstMilliseconds: Double

    private enum CodingKeys: String, CodingKey {
        case frames, dropped, hitches
        case worstMilliseconds = "worst_ms"
    }
}

nonisolated final class AssetChartSampleUITests: XCTestCase {
    nonisolated override func setUpWithError() throws {
        continueAfterFailure = false
    }

    @MainActor
    private func launch(holdsSelection: Bool = false, scenario: String = "open") -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-MonacoAssetDetailSample", scenario]
        if holdsSelection { app.launchArguments.append("-MonacoScrubHolds") }
        app.launch()
        return app
    }

    @MainActor
    private func attach(_ app: XCUIApplication, _ name: String) {
        let attachment = XCTAttachment(screenshot: app.screenshot())
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
    }

    @MainActor
    private func element(_ app: XCUIApplication, _ identifier: String) -> XCUIElement {
        app.descendants(matching: .any).matching(identifier: identifier).firstMatch
    }

    @MainActor
    func testAVerticalSwipeOnTheChartScrollsThePage() throws {
        let app = launch()
        let chart = element(app, "asset-detail-chart")
        XCTAssertTrue(chart.waitForExistence(timeout: 30), "no chart")
        let before = chart.frame.minY

        chart.swipeUp()

        XCTAssertLessThan(chart.frame.minY, before - 20, "the page did not scroll under a vertical swipe on the chart")
        attach(app, "chart-page-scrolled")
    }

    @MainActor
    func testHoldingTheChartMovesTheHeroPrice() throws {
        let app = launch(holdsSelection: true)
        let chart = element(app, "asset-detail-chart")
        XCTAssertTrue(chart.waitForExistence(timeout: 30), "no chart")
        let price = app.staticTexts["asset-detail-price"]
        let before = price.label

        let start = chart.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
        let end = chart.coordinate(withNormalizedOffset: CGVector(dx: 0.2, dy: 0.5))
        start.press(forDuration: 0.6, thenDragTo: end)

        XCTAssertNotEqual(price.label, before, "the hero price did not follow the finger")
        attach(app, "chart-held")
    }

    @MainActor
    func testUnknownScenarioFailsLoudly() throws {
        let app = launch(scenario: "noSuchScenario")
        XCTAssertTrue(
            element(app, "sample-unknown-scenario").waitForExistence(timeout: 30), "no unknown-scenario screen")
    }

    @MainActor
    func testPanHitchesWithThreeHundredBars() throws {
        try measurePan(scenario: "open")
    }

    @MainActor
    func testPanHitchesWithTwentyTwoHundredBars() throws {
        try measurePan(scenario: "candlesLong")
    }

    @MainActor
    private func frameReport(_ app: XCUIApplication, newerThan frames: Int) throws -> FrameReport {
        let report = app.otherElements["frame-stats-report"]
        XCTAssertTrue(report.waitForExistence(timeout: 30), "no frame-stats-report")
        var latest = try decode(report)
        let deadline = Date().addingTimeInterval(20)
        while latest.frames <= frames && Date() < deadline {
            _ = XCTWaiter().wait(for: [XCTestExpectation()], timeout: 1)
            latest = try decode(report)
        }
        return latest
    }

    @MainActor
    private func decode(_ report: XCUIElement) throws -> FrameReport {
        let json = try XCTUnwrap(report.value as? String, "frame-stats-report has no value")
        return try JSONDecoder().decode(FrameReport.self, from: Data(json.utf8))
    }

    @MainActor
    func testPageScrollBaseline() throws {
        try measurePan(scenario: "open", baseline: true)
    }

    @MainActor
    private func measurePan(scenario: String, baseline: Bool = false) throws {
        let app = launch(scenario: scenario)
        app.launchArguments.append("-MonacoFrameStats")
        app.terminate()
        app.launch()
        let chart = element(app, "asset-detail-chart")
        XCTAssertTrue(chart.waitForExistence(timeout: 30), "no chart")
        let before = try frameReport(app, newerThan: 0)
        let name = app.staticTexts["asset-detail-name"]
        for _ in 0..<3 {
            if baseline {
                name.swipeUp(velocity: .fast)
                name.swipeUp(velocity: .fast)
                name.swipeDown(velocity: .fast)
                name.swipeDown(velocity: .fast)
            } else {
                chart.swipeRight(velocity: .fast)
                chart.swipeRight(velocity: .fast)
                chart.swipeLeft(velocity: .fast)
                chart.swipeLeft(velocity: .fast)
            }
        }
        let after = try frameReport(app, newerThan: before.frames)
        let summary =
            "\(scenario)\(baseline ? " page-scroll baseline" : " pan"): frames \(after.frames - before.frames), dropped \(after.dropped - before.dropped), "
            + "hitches \(after.hitches - before.hitches), worst \(after.worstMilliseconds) ms"
        print("PERF " + summary)
        add(XCTAttachment(string: summary))
    }

    @MainActor
    func testScenarioScreenshots() throws {
        let shots: [(name: String, scenario: String)] = [
            ("asset-open", "open"),
            ("asset-candles-long", "candlesLong"),
            ("asset-empty-chart", "emptyChart"),
            ("asset-chart-failed", "chartFailed"),
            ("asset-candles-sparse", "candlesSparse"),
        ]
        for shot in shots {
            let app = XCUIApplication()
            app.launchArguments = ["-MonacoAssetDetailSample", shot.scenario]
            app.launch()
            XCTAssertTrue(app.staticTexts["asset-detail-name"].waitForExistence(timeout: 30), shot.name)
            _ = XCTWaiter().wait(for: [XCTestExpectation()], timeout: 2)
            attach(app, shot.name)
            app.terminate()
        }
    }

    @MainActor
    func testRangeChipsReloadTheChart() throws {
        let app = launch()
        XCTAssertTrue(element(app, "asset-detail-chart").waitForExistence(timeout: 30), "no chart")
        for range in ["1W", "1M", "1Y", "All", "1D"] {
            let chip = app.buttons["asset-range-\(range)"]
            chip.tap()
            let selected = XCTNSPredicateExpectation(predicate: NSPredicate(format: "isSelected == true"), object: chip)
            XCTAssertEqual(XCTWaiter().wait(for: [selected], timeout: 10), .completed, "\(range) is not selected")
            XCTAssertTrue(element(app, "asset-detail-chart").waitForExistence(timeout: 10), "\(range): no chart")
        }
        attach(app, "range-chips")
    }
}
