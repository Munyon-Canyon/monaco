import XCTest

nonisolated final class SettingsNotificationsSampleUITests: XCTestCase {
    nonisolated override func setUpWithError() throws {
        continueAfterFailure = false
    }

    @MainActor
    func testTurnOnOpensMonacosNotificationSettings() throws {
        let app = XCUIApplication()
        app.launchArguments = ["-settingsHarness", "off", "categories"]
        app.launch()

        let row = app.descendants(matching: .any).matching(identifier: "settings-notifications-turn-on").firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 10), "a denied permission should show Turn on")
        row.tap()

        let preferences = XCUIApplication(bundleIdentifier: "com.apple.Preferences")
        XCTAssertTrue(preferences.wait(for: .runningForeground, timeout: 10), "Turn on should hand off to iOS Settings")
        let screenshot = XCTAttachment(screenshot: preferences.screenshot())
        screenshot.name = "ios-settings-after-turn-on-tap"
        screenshot.lifetime = .keepAlways
        add(screenshot)

        #if targetEnvironment(simulator)
        let options = XCTExpectedFailure.Options()
        options.isStrict = false
        XCTExpectFailure(
            "the iOS 27 simulator opens Settings at its root for any app-settings URL (#2405)",
            options: options
        )
        continueAfterFailure = true
        #endif
        XCTAssertTrue(
            preferences.switches["Allow Notifications"].waitForExistence(timeout: 10),
            "iOS Settings should open on Monaco's notification page, not its root"
        )
    }

    @MainActor
    func testCategorySwitchesSaveAndKeepTheOtherOne() throws {
        let app = XCUIApplication()
        app.launchArguments = ["-settingsHarness", "on", "categories"]
        app.launch()

        let decisions = app.switches["settings-category-decisions-switch"]
        let replies = app.switches["settings-category-replies-switch"]
        XCTAssertTrue(decisions.waitForExistence(timeout: 10), "the page should show the Votes and trades switch")
        XCTAssertTrue(replies.exists, "the page should show the Replies and mentions switch")
        XCTAssertFalse(app.staticTexts["Notification choices open soon."].exists, "the caption should be gone")
        let unlocked = NSPredicate(format: "isEnabled == true")
        expectation(for: unlocked, evaluatedWith: decisions)
        waitForExpectations(timeout: 10)

        decisions.tapSwitch()
        let off = NSPredicate(format: "value == '0'")
        expectation(for: off, evaluatedWith: decisions)
        waitForExpectations(timeout: 10)
        XCTAssertEqual(replies.value as? String, "1", "turning one category off should leave the other on")
    }
}
