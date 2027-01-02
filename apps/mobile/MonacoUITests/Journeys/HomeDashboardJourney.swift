import XCTest

enum HomeDashboardJourney {
    static let id = "home/dashboard"
    static let version = 14

    static func recorder() -> JourneyRecorder {
        JourneyRecorder(journey: id, version: version)
    }

    static func text(_ app: XCUIApplication, _ label: String) -> XCUIElement {
        app.staticTexts[label].firstMatch
    }

    static func openHome(_ app: XCUIApplication) {
        app.revealTabBar()
        app.tab("Home").tap()
    }

    static func readsHome(_ app: XCUIApplication, cabalID: String, cabalName: String, recorder: JourneyRecorder) {
        let row = app.element("cabal-row-\(cabalID)")
        let total = app.element("home-portfolio-total")

        recorder.step("S1.1", "the hero shows the total") {
            openHome(app)
            XCTAssertTrue(total.waitForExistence(timeout: 15), "S1.1: no total in the hero within 15 s")
            XCTAssertTrue(total.label.contains("$"), "S1.1: the hero total reads '\(total.label)', not dollars")
            XCTAssertTrue(app.element("home-side-portfolio").exists, "S1.1: no Portfolio and Feed switch")
            XCTAssertTrue(app.element("home-notifications-button").exists, "S1.1: no bell")
            let chip = app.element("home-portfolio-chip")
            XCTAssertTrue(chip.waitForExistence(timeout: 15), "S1.1: no home-portfolio-chip return line within 15 s")
            XCTAssertTrue(chip.label.hasSuffix("past month"), "S1.1: return line '\(chip.label)' lacks past month")
        }

        recorder.step("S1.2", "Deposit and Withdraw") {
            for (id, title) in [("home-add-money-link", "Deposit"), ("home-withdraw-link", "Withdraw")] {
                let button = app.element(id)
                XCTAssertTrue(button.waitForExistence(timeout: 10), "S1.2: no \(id) within 10 s")
                XCTAssertEqual(button.label, title, "S1.2: \(id) reads '\(button.label)'")
            }
            let apy = app.staticTexts.matching(NSPredicate(format: "label CONTAINS 'APY'")).firstMatch
            XCTAssertFalse(apy.exists, "S1.2: Home shows an APY")
        }

        recorder.step("S1.3", "Your cabals lists the seeded cabal") {
            let header = text(app, "Your cabals")
            app.scrollIntoReach(header)
            XCTAssertTrue(header.waitForExistence(timeout: 10), "S1.3: no \"Your cabals\" header")
            ProfileOverviewJourney.reachCabal(app, row)
            XCTAssertTrue(row.waitForExistence(timeout: 15), "S1.3: no Home card for \(cabalName) within 15 s")
        }

        recorder.step("S1.4", "pull to refresh keeps the cabals") {
            app.swipeDown()
            app.swipeDown()
            let start = total.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
            start.press(forDuration: 0.1, thenDragTo: start.withOffset(CGVector(dx: 0, dy: 400)))
            ProfileOverviewJourney.reachCabal(app, row)
            XCTAssertTrue(
                ProfileOverviewJourney.waitUntil(15) { row.exists && text(app, "Your cabals").exists },
                "S1.4: Your cabals or the card for \(cabalName) was gone after the refresh")
        }

        recorder.step("S1.5", "the card opens the cabal") {
            ProfileOverviewJourney.reachCabal(app, row)
            row.tap()
            XCTAssertTrue(
                JoinJourney.waitForLabel(app.element("cabal-header-name"), containing: cabalName, timeout: 15),
                "S1.5: the cabal did not open on Portfolio within 15 s")
        }

        recorder.step("S1.6", "the avatar opens Profile") {
            openHome(app)
            let avatar = app.element("home-profile-button")
            XCTAssertTrue(avatar.waitForExistence(timeout: 10), "S1.6: no avatar at the top right of Home")
            avatar.tap()
            XCTAssertTrue(app.element("profile-card").waitForExistence(timeout: 15), "S1.6: Profile did not show")
            XCTAssertTrue(app.tab("Profile").isSelected, "S1.6: the Profile tab is not selected")
        }

        recorder.step("S1.7", "the chart shows plain range labels") {
            openHome(app)
            app.swipeDown()
            for range in ["1H", "1D", "1W", "1M", "3M", "6M", "ALL"] {
                XCTAssertTrue(
                    app.element("home-portfolio-range-\(range)").waitForExistence(timeout: 10),
                    "S1.7: no \(range) range label within 10 s")
            }
            XCTAssertTrue(app.element("home-portfolio-range-1M").isSelected, "S1.7: 1M is not selected")
        }
    }

    static func emptyOffersFirstUse(_ app: XCUIApplication, recorder: JourneyRecorder) {
        recorder.step("S2.1", "no cabal shows the empty state") {
            openHome(app)
            let title = app.staticTexts.matching(NSPredicate(format: "label CONTAINS 'your friends.'")).firstMatch
            app.scrollIntoReach(title)
            XCTAssertTrue(title.waitForExistence(timeout: 15), "S2.1: no first-use title within 15 s")
            let start = app.element("home-first-use-start")
            let join = app.element("home-first-use-join")
            XCTAssertTrue(start.exists && start.label == "Start a cabal", "S2.1: no \"Start a cabal\" button")
            XCTAssertTrue(join.exists && join.label == "Join a cabal", "S2.1: no \"Join a cabal\" button")
            XCTAssertLessThan(start.frame.minY, join.frame.minY, "S2.1: Start a cabal is not above Join a cabal")
        }

        recorder.step("S2.2", "Start a cabal opens the create screen") {
            let start = app.buttons["Start a cabal"].firstMatch
            app.scrollIntoReach(start)
            start.tap()
            XCTAssertTrue(
                app.element("create-group-name").waitForExistence(timeout: 10),
                "S2.2: the create cabal screen did not show")
        }
    }
}
