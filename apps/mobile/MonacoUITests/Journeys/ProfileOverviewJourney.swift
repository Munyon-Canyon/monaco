import XCTest

enum ProfileOverviewJourney {
    static let id = "profile/overview"
    static let version = 19

    static let signOutTitle = "Sign out of Monaco?"
    static let signOutMessage =
        "You can sign back in with your existing account. This does not withdraw funds or leave your cabals."

    struct Cabal {
        let id: String
        let name: String

        static func handedOff() throws -> Cabal {
            Cabal(id: try JourneyHandoff.read("cabalID"), name: try JourneyHandoff.read("cabalName"))
        }
    }

    static func recorder() -> JourneyRecorder {
        JourneyRecorder(journey: id, version: version)
    }

    static func waitUntil(_ timeout: TimeInterval, _ condition: () -> Bool) -> Bool {
        FirstRunJourney.waitUntil(timeout, condition)
    }

    static func openProfile(_ app: XCUIApplication, step: String) {
        app.revealTabBar()
        app.tab("Profile").tap()
        app.popToRoot()
        XCTAssertTrue(
            app.element("profile-card").waitForExistence(timeout: 15), "\(step): the Profile card did not show")
    }

    static func sections(_ app: XCUIApplication, cabal: Cabal, recorder: JourneyRecorder) {
        recorder.step("S1.1", "open Profile and read the header") {
            openProfile(app, step: "S1.1")
            XCTAssertFalse(
                app.staticTexts["profile-display-name"].label.isEmpty, "S1.1: no display name on the header")
            let handle = app.element("profile-handle")
            XCTAssertTrue(
                handle.exists && handle.label.hasPrefix("@"), "S1.1: the handle does not read '@' and the handle")
        }

        recorder.step("S1.2", "read this month's profit") {
            let profit = app.element("profile-pnl")
            XCTAssertTrue(profit.waitForExistence(timeout: 15), "S1.2: no profit figure within 15 s")
            XCTAssertEqual(
                profit.label, "Profit this month",
                "S1.2: the figure is named '\(profit.label)', not 'Profit this month'")
        }

        recorder.step("S1.3", "find the cabal under Cabals") {
            tapPortfolioTab(app)
            let cabalRow = row(app, cabal)
            reachCabal(app, cabalRow)
            XCTAssertTrue(
                cabalRow.waitForExistence(timeout: 10), "S1.3: no row for '\(cabal.name)' on the Portfolio tab")
            XCTAssertTrue(
                cabalRow.label.contains(cabal.name), "S1.3: the row reads '\(cabalRow.label)', not '\(cabal.name)'")
            XCTAssertFalse(
                cabalRow.label.contains("voter"), "S1.3: the row reads '\(cabalRow.label)', which names a 'voter'")
        }

        recorder.step("S1.4", "find the Settings button") {
            let settings = app.element("profile-settings-row")
            XCTAssertTrue(settings.waitForExistence(timeout: 5), "S1.4: no Settings button on Profile")
            XCTAssertTrue(
                settings.label.contains("Settings"), "S1.4: the button reads '\(settings.label)', not 'Settings'")
        }

        recorder.step("S1.5", "read the You and friends row") {
            let friends = app.element("profile-friends-row")
            XCTAssertTrue(friends.waitForExistence(timeout: 10), "S1.5: no You and friends row")
            XCTAssertTrue(
                friends.label.contains("You and friends"),
                "S1.5: the row reads '\(friends.label)', not 'You and friends'")
        }
    }

    static func pullToRefresh(_ app: XCUIApplication, cabal: Cabal, recorder: JourneyRecorder) {
        let header = app.element("profile-card")

        recorder.step("S2.1", "open Profile") {
            openProfile(app, step: "S2.1")
        }

        recorder.step("S2.2", "pull down and keep every section") {
            let start = header.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.2))
            start.press(forDuration: 0.1, thenDragTo: start.withOffset(CGVector(dx: 0, dy: 400)))
            XCTAssertTrue(
                waitUntil(15) {
                    header.exists && app.element("profile-pnl").exists
                }, "S2.2: the header or the profit figure was gone after the refresh")
            tapPortfolioTab(app)
            let cabalRow = row(app, cabal)
            reachCabal(app, cabalRow)
            XCTAssertTrue(
                cabalRow.waitForExistence(timeout: 15), "S2.2: the row for '\(cabal.name)' was gone after the refresh")
        }
    }

    static func openCabal(_ app: XCUIApplication, cabal: Cabal, recorder: JourneyRecorder) {
        recorder.step("S3.1", "open the cabal from Cabals") {
            openProfile(app, step: "S3.1")
            tapPortfolioTab(app)
            let cabalRow = row(app, cabal)
            reachCabal(app, cabalRow)
            XCTAssertTrue(cabalRow.waitForExistence(timeout: 15), "S3.1: no row for '\(cabal.name)'")
            cabalRow.tap()
            app.expectCabalOpenedOnChat(cabal.name, step: "S3.1")
        }
    }

    static func openExplorer(_ app: XCUIApplication, recorder: JourneyRecorder) {
        let advanced = app.element("settings-advanced")
        let solscan = app.element("settings-explorer-solscan")

        recorder.step("S4.1", "open Settings") {
            openProfile(app, step: "S4.1")
            let settings = app.element("profile-settings-row")
            settings.tap()
            XCTAssertTrue(app.navigationBars["Settings"].waitForExistence(timeout: 10), "S4.1: Settings did not open")
            app.element("settings-privacy").tap()
            XCTAssertTrue(advanced.waitForExistence(timeout: 10), "S4.1: no 'Block explorers' row in Privacy")
            XCTAssertTrue(
                advanced.label.contains("Block explorers"),
                "S4.1: the row reads '\(advanced.label)', not 'Block explorers'")
        }

        recorder.step("S4.2", "open Advanced") {
            advanced.tap()
            XCTAssertTrue(
                app.navigationBars["Block explorers"].waitForExistence(timeout: 5),
                "S4.2: Block explorers did not open")
            XCTAssertTrue(solscan.label.contains("Solscan explorer"), "S4.2: no 'Solscan explorer' row")
        }

        recorder.step("S4.3", "open Solscan in Safari") {
            solscan.tap()
            let safari = XCUIApplication(bundleIdentifier: "com.apple.mobilesafari")
            XCTAssertTrue(safari.wait(for: .runningForeground, timeout: 15), "S4.3: Safari did not open")
            app.activate()
        }
    }

    static func shareReturn(_ app: XCUIApplication, recorder: JourneyRecorder) {
        recorder.step("S5.1", "open the share screen") {
            openProfile(app, step: "S5.1")
            let friends = app.element("profile-friends-row")
            reachCabal(app, friends)
            friends.tap()
            let button = app.buttons["profile-share-button"]
            XCTAssertTrue(button.waitForExistence(timeout: 15), "S5.1: no share button within 15 s")
            button.tap()
            XCTAssertTrue(
                app.element("share-screen").waitForExistence(timeout: 15),
                "S5.1: the share screen did not open within 15 s")
            shareDock(app)
        }

        recorder.step("S5.3", "copy the image") {
            copyImage(app)
        }

        recorder.step("S5.2", "close the share screen") {
            app.tapBack()
            XCTAssertTrue(
                app.navigationBars["You and friends"].waitForExistence(timeout: 5),
                "S5.2: You and friends did not come back within 5 s")
        }
    }

    static func signOut(_ app: XCUIApplication, recorder: JourneyRecorder) {
        let button = app.buttons["profileSignOutButton"]
        let confirm = app.buttons["profile-sign-out-confirm"]
        let stay = app.buttons["profile-sign-out-cancel"]
        let everywhere = app.buttons["settings-sign-out-everywhere"]
        let everywhereConfirm = app.buttons["profile-sign-out-everywhere-confirm"]
        let everywhereStay = app.buttons["profile-sign-out-everywhere-cancel"]

        recorder.step("S6.1", "ask to sign out") {
            openProfile(app, step: "S6.1")
            let settings = app.element("profile-settings-row")
            settings.tap()
            XCTAssertTrue(app.navigationBars["Settings"].waitForExistence(timeout: 10), "S6.1: Settings did not open")
            app.scrollIntoReach(button)
            button.tap()
            XCTAssertTrue(confirm.waitForExistence(timeout: 5), "S6.1: Sign out did not ask to confirm")
            XCTAssertTrue(app.staticTexts[signOutTitle].exists, "S6.1: the confirm does not read '\(signOutTitle)'")
            XCTAssertTrue(app.staticTexts[signOutMessage].exists, "S6.1: the confirm does not read '\(signOutMessage)'")
        }

        recorder.step("S6.2", "stay signed in") {
            XCTAssertTrue(stay.exists, "S6.2: the confirm has no 'Stay signed in' button")
            stay.tap()
            XCTAssertTrue(confirm.waitForNonExistence(timeout: 5), "S6.2: 'Stay signed in' did not close the confirm")
            XCTAssertTrue(
                app.navigationBars["Settings"].exists, "S6.2: Settings is gone after the confirm closed")
        }

        recorder.step("S6.3", "ask to sign out of all devices") {
            app.element("settings-privacy").tap()
            XCTAssertTrue(everywhere.waitForExistence(timeout: 5), "S6.3: no 'Sign out of all devices' row in Privacy")
            everywhere.tap()
            XCTAssertTrue(everywhereConfirm.waitForExistence(timeout: 5), "S6.3: the row did not ask to confirm")
            XCTAssertTrue(
                app.staticTexts[signOutEverywhereTitle].exists,
                "S6.3: the confirm does not read '\(signOutEverywhereTitle)'")
            XCTAssertTrue(
                app.staticTexts.matching(NSPredicate(format: "label == %@", signOutEverywhereMessage))
                    .firstMatch.exists,
                "S6.3: the confirm does not read '\(signOutEverywhereMessage)'")
            XCTAssertTrue(everywhereStay.exists, "S6.3: the confirm has no 'Stay signed in' button")
        }

        recorder.step("S6.4", "stay signed in") {
            everywhereStay.tap()
            XCTAssertTrue(
                everywhereConfirm.waitForNonExistence(timeout: 5), "S6.4: 'Stay signed in' did not close the confirm")
            XCTAssertTrue(
                app.navigationBars["Privacy"].exists, "S6.4: Privacy is gone after the confirm closed")
            app.tapBack()
        }

        recorder.step("S6.5", "sign out") {
            app.scrollIntoReach(button)
            button.tap()
            XCTAssertTrue(confirm.waitForExistence(timeout: 5), "S6.5: Sign out did not ask to confirm")
            confirm.tap()
            XCTAssertTrue(app.tab("Home").waitForNonExistence(timeout: 15), "S6.5: the tab bar stayed after sign-out")
            if SignInJourney.currentScreen(app) == .invite {
                app.buttons["invite-skip-button"].tap()
            }
            XCTAssertEqual(SignInJourney.currentScreen(app), .login, "S6.5: the login form did not show")
        }
    }

    static func totals(_ app: XCUIApplication, cabal: Cabal, recorder: JourneyRecorder) {
        recorder.step("S7.1", "the figure reads dollars") {
            openProfile(app, step: "S7.1")
            let profit = app.element("profile-pnl")
            XCTAssertTrue(
                waitUntil(15) { (profit.value as? String ?? "").contains("dollar") },
                "S7.1: the profit reads '\(profit.value as? String ?? "")', not a dollar figure")
        }

        recorder.step("S7.2", "the cabal card shows its value") {
            tapPortfolioTab(app)
            let card = row(app, cabal)
            reachCabal(app, card)
            XCTAssertTrue(card.waitForExistence(timeout: 15), "S7.2: no row for '\(cabal.name)'")
            XCTAssertTrue(card.label.contains("$"), "S7.2: the row reads '\(card.label)', not a share in dollars")
        }
    }
}
