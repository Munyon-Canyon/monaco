import XCTest

enum CabalsPotJourney {
    static let id = "cabals/pot"
    static let version = 12

    static let screenTimeout: TimeInterval = 15

    static func recorder() -> JourneyRecorder {
        JourneyRecorder(journey: id, version: version)
    }

    static func cabal(run: String) -> String { "QA slice \(run)" }

    static func openFromSearch(_ app: XCUIApplication, run: String, step: String) {
        JoinJourney.openBySearch(app, cabal(run: run), step: step)
    }

    static func openShare(_ app: XCUIApplication, step: String) {
        let more = app.buttons["cabal-more-button"]
        XCTAssertTrue(more.waitForExistence(timeout: screenTimeout), "\(step): no More button within 15 s")
        more.tap()
        let share = app.buttons["Share cabal"].firstMatch
        XCTAssertTrue(share.waitForExistence(timeout: 5), "\(step): the More menu has no Share cabal")
        share.tap()
    }

    static func howToStart(_ app: XCUIApplication, run: String, recorder: JourneyRecorder) {
        recorder.step("S1.1", "open the cabal") {
            openFromSearch(app, run: run, step: "S1.1")
        }

        recorder.step("S1.2", "the setup list says what comes next") {
            XCTAssertTrue(
                app.element("cabal-setup").waitForExistence(timeout: screenTimeout), "S1.2: no cabal-setup within 15 s")
            for title in ["Start a cabal", "Invite friends", "Put money in", "Propose a stock"] {
                XCTAssertTrue(app.staticTexts[title].firstMatch.exists, "S1.2: the setup list has no \(title)")
            }
            let invite = app.buttons["cabal-empty-invite"]
            XCTAssertTrue(invite.exists && invite.label == "Invite", "S1.2: no Invite button on the second step")
        }

        recorder.step("S1.3", "no treasury and no share before any money") {
            for id in ["cabal-pot-value", "cabal-share-value"] {
                XCTAssertFalse(app.element(id).exists, "S1.3: \(id) shows in a cabal with no money")
            }
        }
    }

    static func shareGain(_ app: XCUIApplication, run: String, recorder: JourneyRecorder) {
        recorder.step("S2.1", "open the cabal") {
            app.popToRoot()
            openFromSearch(app, run: run, step: "S2.1")
        }

        recorder.step("S2.2", "the share button opens the share screen") {
            openShare(app, step: "S2.2")
            XCTAssertTrue(
                app.element("share-screen").waitForExistence(timeout: screenTimeout),
                "S2.2: the share screen did not open within 15 s"
            )
        }

        recorder.step("S2.3", "back returns to the cabal") {
            app.tapBack()
            XCTAssertTrue(
                app.element("cabal-header-name").waitForExistence(timeout: 5),
                "S2.3: the cabal screen did not come back within 5 s"
            )
        }

        recorder.step("S2.4", "Copy image says Image copied.") {
            openShare(app, step: "S2.4")
            XCTAssertTrue(
                app.element("share-screen").waitForExistence(timeout: screenTimeout),
                "S2.4: the share screen did not open within 15 s"
            )
            for (id, title) in [("pnl", "Show $"), ("trades", "Show trades"), ("code", "Show code")] {
                let chip = app.element("share-eye-\(id)")
                XCTAssertTrue(
                    JoinJourney.waitForLabel(chip, containing: title, timeout: 5), "S2.4: the dock shows no \(title)")
            }
            let send = app.buttons["share-send"]
            XCTAssertTrue(send.waitForExistence(timeout: 5), "S2.4: no Share button in the dock")
            let copy = app.buttons["share-copy-image"]
            XCTAssertTrue(copy.waitForExistence(timeout: 5), "S2.4: no Copy image button in the dock")
            copy.tap()
            JoinJourney.waitForToast(app, "Image copied.", step: "S2.4")
            XCTAssertTrue(send.exists, "S2.4: Share is gone after Copy image")
        }

        recorder.step("S2.5", "back returns to the cabal") {
            app.tapBack()
            XCTAssertTrue(
                app.element("cabal-header-name").waitForExistence(timeout: 5),
                "S2.5: the cabal screen did not come back within 5 s"
            )
        }
    }
}
