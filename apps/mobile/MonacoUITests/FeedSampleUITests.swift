import XCTest

nonisolated final class FeedSampleUITests: XCTestCase {
    nonisolated override func setUpWithError() throws {
        continueAfterFailure = false
    }

    @MainActor
    func testFollowingNobodyOffersPeopleToFollowAndInvite() {
        let app = launch("-feedHarness", "followsNobody")
        let title = app.staticTexts["Follow a few people"]
        XCTAssertTrue(title.waitForExistence(timeout: 15), "no people to follow")
        let follow = app.buttons.matching(NSPredicate(format: "identifier BEGINSWITH 'feed-follow-'")).firstMatch
        XCTAssertTrue(follow.waitForExistence(timeout: 10), "no Follow on a person")
        let before = follow.label
        follow.tap()
        let changed = XCTNSPredicateExpectation(predicate: NSPredicate(format: "label != %@", before), object: follow)
        XCTAssertEqual(XCTWaiter().wait(for: [changed], timeout: 5), .completed, "Follow did not change")
        screenshot(app, "feed-follows-nobody")

        app.element("feed-invite").tap()
        XCTAssertTrue(title.waitForNonExistence(timeout: 10), "Invite friends opened nothing")
    }

    @MainActor
    func testFeedRootShowsTheTabBarWithHomeSelected() {
        let app = launch("-feedHarness", "items")
        XCTAssertTrue(app.buttons["feed-filter"].waitForExistence(timeout: 15), "the feed did not load")
        for tab in ["tab-home", "tab-cabals", "tab-assets", "tab-profile"] {
            XCTAssertTrue(app.buttons[tab].exists, "the Feed root has no \(tab)")
        }
        XCTAssertTrue(app.buttons["tab-home"].isSelected, "Feed is a side of Home")
    }

    @MainActor
    func testTheChipsAndTheMenuPickWhoseTradesShow() {
        let app = launch("-feedHarness", "items")
        let forYou = app.element("feed-scope-For you")
        XCTAssertTrue(forYou.waitForExistence(timeout: 15), "no For you chip")
        XCTAssertTrue(forYou.isSelected, "For you is not chosen by default")
        app.element("feed-scope-Following").tap()
        XCTAssertTrue(app.element("feed-scope-Following").isSelected, "Following did not take")
        app.buttons["feed-filter"].tap()
        for option in FeedBrowseJourney.filterOptions {
            XCTAssertTrue(
                FeedBrowseJourney.menuItem(app, option).waitForExistence(timeout: 5), "no \(option) in the menu")
        }
        FeedBrowseJourney.menuItem(app, "feed-muted-link").tap()
        XCTAssertTrue(app.navigationBars["Muted"].waitForExistence(timeout: 5), "Muted did not open")
    }

    @MainActor
    func testAReactionSticksAndReplyOpensThePost() {
        let app = launch("-feedHarness", "items")
        let id = "00000000-0000-7000-8000-0000000fe105"
        let key = "feed-\(id)"
        XCTAssertTrue(app.buttons["feed-filter"].waitForExistence(timeout: 15), "the feed did not load")
        FeedReactAndReplyJourney.addReaction(app, to: key, search: "fire", hex: "1F525", step: "feed sample")
        let chip = app.element("reaction-chip-\(key)-1F525")
        XCTAssertTrue(chip.waitForExistence(timeout: 10), "the reaction did not stick as a chip")
        XCTAssertTrue(chip.label.contains("1"), "the chip does not count the reaction: \(chip.label)")

        let reply = app.element("feed-reply-\(id)")
        app.scrollIntoReach(reply)
        XCTAssertTrue(reply.waitForExistence(timeout: 5), "no reply control on the post")
        reply.tap()
        let close = app.element("reply-sheet-close")
        XCTAssertTrue(close.waitForExistence(timeout: 10), "the reply control opened no reply sheet")
    }

    @MainActor
    func testALoadMoreFailureShowsTheNoticeAndRetryLoadsTheNextPage() {
        let app = launch("-feedHarness", "loadMoreFailed")
        let retry = app.buttons["feed-load-more-retry"]
        var swipes = 0
        let bar = app.buttons["tab-home"]
        while !retry.exists || retry.frame.maxY > bar.frame.minY, swipes < 8 {
            app.swipeUp()
            swipes += 1
        }
        XCTAssertTrue(retry.waitForExistence(timeout: 10), "no Retry older updates")
        XCTAssertLessThanOrEqual(retry.frame.maxY, bar.frame.minY, "the tab bar covers Retry")
        XCTAssertTrue(
            app.staticTexts["Older updates couldn’t load. The items above are still here."].exists, "no notice")
        retry.tap()
        XCTAssertTrue(retry.waitForNonExistence(timeout: 10), "the retry did not load the last page")
        let caughtUp = app.element("feed-caught-up")
        swipes = 0
        while !caughtUp.exists, swipes < 8 {
            app.swipeUp()
            swipes += 1
        }
        XCTAssertTrue(caughtUp.exists, "the feed never says you are caught up")
    }

    @MainActor
    func testReplyingShowsItsTargetAndAnEmptyFieldCannotSend() {
        let app = launch("-feedPostHarness", "ready")
        let send = app.buttons["comment-composer-send"]
        XCTAssertTrue(send.waitForExistence(timeout: 15), "no send disc")
        XCTAssertFalse(send.isEnabled, "an empty field can send")
        let reply = app.buttons.matching(NSPredicate(format: "identifier BEGINSWITH 'comment-reply-'")).firstMatch
        XCTAssertTrue(reply.waitForExistence(timeout: 10), "no Reply")
        reply.tap()
        XCTAssertTrue(app.staticTexts["Reply to Nora"].waitForExistence(timeout: 5), "no reply sheet")
        app.buttons["reply-sheet-close"].tap()
        XCTAssertTrue(app.staticTexts["Reply to Nora"].waitForNonExistence(timeout: 5), "close kept the sheet")
    }

    @MainActor
    func testAFailedSendKeepsTheTextAndShowsTheNotice() {
        let app = launch("-feedPostHarness", "failed")
        let field = app.textFields["comment-composer-field"]
        XCTAssertTrue(field.waitForExistence(timeout: 15), "no composer field")
        field.tap()
        field.typeText("Count me in.")
        app.buttons["comment-composer-send"].tap()
        XCTAssertTrue(
            app.staticTexts["Your reply wasn’t sent. Your text is still here."].waitForExistence(timeout: 10),
            "no failure notice")
        XCTAssertEqual(field.value as? String, "Count me in.", "the draft was lost")
    }

    @MainActor
    func testAnUnavailablePostHidesTheComposerAndGoesBackToTheFeed() {
        let app = launch("-feedPostHarness", "unavailable")
        let back = app.buttons["Back to feed"]
        XCTAssertTrue(back.waitForExistence(timeout: 15), "no Back to feed")
        XCTAssertFalse(app.buttons["comment-composer-send"].exists, "the composer is still there")
        back.tap()
        XCTAssertTrue(app.buttons["feed-filter"].waitForExistence(timeout: 10), "did not return to the feed")
    }

    @MainActor
    func testAShortTapOnAReactionChipStillTogglesIt() {
        let app = launch("-feedHarness", "items")
        XCTAssertTrue(app.buttons["feed-filter"].waitForExistence(timeout: 15), "the feed did not load")
        let chip = app.descendants(matching: .any)
            .matching(NSPredicate(format: "identifier BEGINSWITH %@", "reaction-chip-feed-")).firstMatch
        XCTAssertTrue(chip.waitForExistence(timeout: 10), "no reaction chip on a feed post")
        let before = chip.label
        let changed = XCTNSPredicateExpectation(predicate: NSPredicate(format: "label != %@", before), object: chip)
        chip.tap()
        XCTAssertEqual(
            XCTWaiter().wait(for: [changed], timeout: 5), .completed,
            "tapping the chip did not toggle it, label stayed \(before)")
        let tray = app.descendants(matching: .any)
            .matching(NSPredicate(format: "identifier BEGINSWITH %@", "reaction-tray-")).firstMatch
        XCTAssertFalse(tray.exists, "a tap opened the reaction tray")
        screenshot(app, "feed-reaction-chip-tap")
    }

    @MainActor
    func testHoldingAPostLiftsItWithReactionsAndActions() {
        let app = launch("-feedHarness", "items")
        let body = app.descendants(matching: .any)
            .matching(NSPredicate(format: "identifier BEGINSWITH %@", "feed-cell-")).firstMatch
        XCTAssertTrue(body.waitForExistence(timeout: 15), "no post on the feed")
        body.press(forDuration: 1.0)
        XCTAssertTrue(app.element("reaction-tray-1F44D").waitForExistence(timeout: 5), "no reactions over the post")
        for action in ["like", "reply", "share", "mute"] {
            XCTAssertTrue(app.element("feed-action-\(action)").exists, "no \(action) in the menu")
        }
        screenshot(app, "feed-post-held")
        app.element("feed-action-mute").tap()
        XCTAssertTrue(
            app.confirmDialogButton("Hide this post").waitForExistence(timeout: 5), "Hide or mute opened nothing")
    }

    @MainActor
    private func launch(_ arguments: String...) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = arguments
        app.launch()
        return app
    }

    @MainActor
    private func screenshot(_ app: XCUIApplication, _ name: String) {
        let attachment = XCTAttachment(screenshot: app.screenshot())
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
    }
}
