import XCTest

enum CabalsBrowseJourney {
    static let id = "cabals/browse"
    static let version = 12

    static let screenTimeout: TimeInterval = 15

    static func recorder() -> JourneyRecorder {
        JourneyRecorder(journey: id, version: version)
    }

    static func mine(run: String) -> String { "QA mine \(run)" }
    static func ask(run: String) -> String { "QA ask \(run)" }

    static func enterButton(_ app: XCUIApplication, label: String) -> XCUIElement {
        app.buttons.matching(
            NSPredicate(format: "identifier BEGINSWITH 'cabals-search-enter-' AND label == %@", label)
        ).firstMatch
    }

    static func tile(_ app: XCUIApplication, named name: String) -> XCUIElement {
        app.buttons.matching(
            NSPredicate(format: "identifier BEGINSWITH 'cabals-tile-' AND label CONTAINS %@", name)
        ).firstMatch
    }

    static func assertResult(_ app: XCUIApplication, named name: String, reads caption: String, step: String) {
        let row = JoinJourney.result(app, named: name).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 10), "\(step): no search result named \(name) within 10 s")
        XCTAssertEqual(
            JoinJourney.result(app, named: name).count, 1, "\(step): \(name) is in the results more than once")
        XCTAssertTrue(row.label.contains(caption), "\(step): the result does not read \(caption): \(row.label)")
    }

    static func browses(_ app: XCUIApplication, run: String, recorder: JourneyRecorder) {
        recorder.step("S1.1", "open the Cabals tab and see your cabals") {
            app.tab("Cabals").tap()
            let mineTile = tile(app, named: mine(run: run))
            XCTAssertTrue(
                mineTile.waitForExistence(timeout: screenTimeout), "S1.1: no My cabals card for \(mine(run: run))")
            XCTAssertTrue(app.staticTexts["My cabals"].exists, "S1.1: no My cabals header")
            XCTAssertTrue(app.element("cabals-search-button").exists, "S1.1: no search field")
            JoinJourney.snap(app, "S1-A-cabals-tab")
        }

        recorder.step("S1.2", "the + offers to start or join a cabal") {
            app.element("cabals-new-button").tap()
            XCTAssertTrue(
                app.element("cabals-menu-start").waitForExistence(timeout: 10), "S1.2: the sheet has no Start a cabal")
            XCTAssertTrue(app.element("cabals-menu-join").exists, "S1.2: the sheet has no Join a cabal")
            app.element("cabals-menu-join").tap()
            XCTAssertTrue(
                app.element("join-link-field").waitForExistence(timeout: 10), "S1.2: no invite link field")
            app.tapBack()
        }

        recorder.step("S1.3", "open a tile") {
            let mineTile = tile(app, named: mine(run: run))
            XCTAssertTrue(app.revealInGrid(mineTile), "S1.3: the card for \(mine(run: run)) is out of reach")
            mineTile.tap()
            XCTAssertTrue(
                app.waitForCabalTitle(mine(run: run), timeout: screenTimeout),
                "S1.3: the cabal screen for \(mine(run: run)) did not show"
            )
        }

        recorder.step("S1.4", "search for the request cabal") {
            app.waitForToastGone()
            app.tapBack()
            CabalsDiscoverJourney.openFind(app, step: "S1.4")
            JoinJourney.search(app, for: ask(run: run), step: "S1.4")
            assertResult(app, named: ask(run: run), reads: "1 member", step: "S1.4")
            XCTAssertTrue(
                enterButton(app, label: "Request to join \(ask(run: run))").waitForExistence(timeout: 10),
                "S1.4: no Request on the request cabal's row"
            )
        }

        recorder.step("S1.5", "ask from the row") {
            enterButton(app, label: "Request to join \(ask(run: run))").tap()
            JoinJourney.waitForToast(app, "Request sent. You'll be in once the creator says yes.", step: "S1.5")
            XCTAssertTrue(
                app.element("cabals-search-requested").waitForExistence(timeout: 10),
                "S1.5: the row does not read Request sent"
            )
        }
    }

    static func holdsATile(_ app: XCUIApplication, run: String, recorder: JourneyRecorder) {
        recorder.step("S2.1", "press and hold a tile") {
            if JoinJourney.searchField(app).exists { app.tapBack() }
            for _ in 0..<3 where !app.element("cabals-grid").exists {
                app.tab("Cabals").tap()
                _ = app.element("cabals-grid").waitForExistence(timeout: 5)
            }
            let held = tile(app, named: mine(run: run))
            for _ in 0..<4 where !held.isHittable { app.swipeDown() }
            XCTAssertTrue(held.isHittable || app.revealInGrid(held), "S2.1: no tile for \(mine(run: run))")
            held.press(forDuration: 1.0)
            for item in ["Fund", "Propose buy", "Invite", "Share"] {
                XCTAssertTrue(
                    menuItem(app, item).waitForExistence(timeout: 10), "S2.1: the menu has no \(item)")
            }
            XCTAssertFalse(
                app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Vote on'")).firstMatch.exists,
                "S2.1: the menu offers a vote with none open")
        }

        recorder.step("S2.2", "Fund opens the keypad and closing returns to the tab") {
            menuItem(app, "Fund").tap()
            XCTAssertTrue(
                app.element("amount-keypad-screen").waitForExistence(timeout: 10), "S2.2: Fund did not open the keypad")
            app.element("amount-keypad-close").tap()
            XCTAssertTrue(
                app.element("cabals-grid").waitForExistence(timeout: 10), "S2.2: closing did not return to the tab")
        }
    }

    static func menuItem(_ app: XCUIApplication, _ title: String) -> XCUIElement {
        app.buttons.matching(NSPredicate(format: "label == %@", title)).firstMatch
    }
}
