import XCTest

enum FeedBrowseJourney {
    static let id = "feed/browse"
    static let version = 10
    static let chips = ["feed-scope-For you", "feed-scope-Following"]
    static let filterOptions = ["feed-scope-Your cabals", "feed-scope-Everyone", "feed-muted-link"]

    static func recorder() -> JourneyRecorder {
        JourneyRecorder(journey: id, version: version)
    }

    static func joinedCabal(run: String) -> String { "QA feed \(run)" }
    static func ownCabal(run: String) -> String { "QA own \(run)" }
    static func thesis(run: String) -> String { "QA proposal \(run)" }

    static func text(_ app: XCUIApplication, containing fragment: String) -> XCUIElement {
        app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", fragment)).firstMatch
    }

    static func openFeed(_ app: XCUIApplication, step: String) {
        app.element("home-side-feed").tap()
        XCTAssertTrue(app.element("feed-root").waitForExistence(timeout: 15), "\(step): no Feed tab within 15 s")
    }

    static func menuItem(_ app: XCUIApplication, _ identifier: String) -> XCUIElement {
        let label =
            identifier == "feed-muted-link"
            ? "Muted"
            : identifier.replacingOccurrences(of: "feed-scope-", with: "")
        return app.buttons.matching(NSPredicate(format: "identifier == %@ OR label == %@", identifier, label))
            .firstMatch
    }

    static func openFilter(_ app: XCUIApplication) {
        app.element("feed-filter").tap()
    }

    static func closeFilter(_ app: XCUIApplication) {
        guard menuItem(app, filterOptions[0]).exists else { return }
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.08, dy: 0.6)).tap()
    }

    static func choose(_ app: XCUIApplication, _ options: String...) {
        openFilter(app)
        for option in options {
            let item = menuItem(app, option)
            XCTAssertTrue(item.waitForExistence(timeout: 5), "no \(option) in the filter menu")
            item.tap()
        }
        closeFilter(app)
    }

    static func scopeAndDefault(_ app: XCUIApplication, run: String, recorder: JourneyRecorder) {
        recorder.step("S1.1", "open the Feed tab") {
            openFeed(app, step: "S1.1")
            for chip in chips {
                XCTAssertTrue(app.element(chip).waitForExistence(timeout: 15), "S1.1: no \(chip)")
            }
            XCTAssertTrue(app.element(chips[0]).isSelected, "S1.1: For you is not chosen by default")
            openFilter(app)
            for option in filterOptions {
                XCTAssertTrue(menuItem(app, option).waitForExistence(timeout: 5), "S1.1: no \(option) in the menu")
            }
            closeFilter(app)
        }

        recorder.step("S1.2", "the default scope shows the seeded cabal") {
            XCTAssertTrue(
                text(app, containing: "started \(joinedCabal(run: run))").waitForExistence(timeout: 15),
                "S1.2: no 'started \(joinedCabal(run: run))' cell within 15 s"
            )
        }

        recorder.step("S1.3", "the Feed has no search field and no bell") {
            XCTAssertFalse(app.textFields["monaco-search-field"].exists, "S1.3: the Feed has a search field")
            XCTAssertFalse(app.element("feed-bell").exists, "S1.3: the Feed has a bell")
        }

        recorder.step("S1.4", "Your cabals shows the cabal A started") {
            choose(app, "feed-scope-Your cabals")
            XCTAssertTrue(
                text(app, containing: "started \(ownCabal(run: run))").waitForExistence(timeout: 15),
                "S1.4: no 'started \(ownCabal(run: run))' cell within 15 s"
            )
        }
    }

    static func following(_ app: XCUIApplication, run: String, recorder: JourneyRecorder) {
        recorder.step("S2.1", "Following hides people A does not follow") {
            openFeed(app, step: "S2.1")
            app.element("feed-scope-Following").tap()
            XCTAssertFalse(
                text(app, containing: "started \(joinedCabal(run: run))").waitForExistence(timeout: 5),
                "S2.1: Following shows a cabal started by someone A does not follow"
            )
        }

        recorder.step("S2.2", "Following with no follows says how to fix it") {
            XCTAssertTrue(
                app.staticTexts["Follow a few people"].firstMatch.waitForExistence(timeout: 10),
                "S2.2: no 'Follow a few people' within 10 s"
            )
            XCTAssertEqual(
                app.element("feed-invite").label, "Invite friends", "S2.2: no 'Invite friends' under the people")
        }
    }

    static func cellTaps(_ app: XCUIApplication, run: String, recorder: JourneyRecorder) {
        recorder.step("S3.1", "a cabal cell opens its post") {
            openFeed(app, step: "S3.1")
            app.element("feed-scope-For you").tap()
            let cell = text(app, containing: "started \(joinedCabal(run: run))")
            XCTAssertTrue(cell.waitForExistence(timeout: 15), "S3.1: no 'started \(joinedCabal(run: run))' cell")
            cell.tap()
            XCTAssertTrue(
                app.element("feed-item-detail").waitForExistence(timeout: 15),
                "S3.1: the cell did not open the post page for \(joinedCabal(run: run)) within 15 s"
            )
        }

        recorder.step("S3.2", "a proposal cell opens the proposal") {
            app.navigationBars.buttons.element(boundBy: 0).tap()
            let open = app.descendants(matching: .any)
                .matching(
                    NSPredicate(
                        format: "identifier BEGINSWITH 'feed-cell-' AND label CONTAINS %@", thesis(run: run))
                ).firstMatch
            XCTAssertTrue(open.waitForExistence(timeout: 15), "S3.2: no proposal post within 15 s")
            open.tap()
            XCTAssertTrue(
                app.element("proposal-vote-yes").waitForExistence(timeout: 15),
                "S3.2: the proposal did not open within 15 s"
            )
            XCTAssertTrue(
                text(app, containing: thesis(run: run)).waitForExistence(timeout: 10),
                "S3.2: the proposal does not read '\(thesis(run: run))'"
            )
            XCTAssertFalse(app.element("monaco-toast-banner").exists, "S3.2: a toast showed: the tap voted")
        }

        recorder.step("S3.3", "hide a cell") {
            app.navigationBars.buttons.element(boundBy: 0).tap()
            let cell = text(app, containing: "started \(joinedCabal(run: run))")
            XCTAssertTrue(cell.waitForExistence(timeout: 15), "S3.3: no 'started \(joinedCabal(run: run))' cell")
            cell.press(forDuration: 1)
            let mute = app.element("feed-action-mute")
            XCTAssertTrue(mute.waitForExistence(timeout: 5), "S3.3: no 'Hide or mute' action")
            mute.tap()
            let hide = app.confirmDialogButton("Hide this post")
            XCTAssertTrue(hide.waitForExistence(timeout: 5), "S3.3: no 'Hide this post' action")
            hide.tap()
            XCTAssertFalse(cell.waitForExistence(timeout: 5), "S3.3: the hidden cell is still there")
        }
    }
}
