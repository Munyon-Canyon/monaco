import XCTest

nonisolated final class ProposalFeedSampleUITests: XCTestCase {
    @MainActor private var app: XCUIApplication!

    @MainActor
    private func launch(_ scenario: String, arguments: [String] = []) {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["-MonacoProposalSample", scenario] + arguments
        app.launch()
    }

    @MainActor
    private func capture(_ name: String) {
        let shot = XCUIScreen.main.screenshot()
        let attachment = XCTAttachment(screenshot: shot)
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
        if let dir = ProcessInfo.processInfo.environment["MONACO_QA_SCREENSHOT_DIR"], !dir.isEmpty {
            try? shot.pngRepresentation.write(to: URL(fileURLWithPath: dir).appendingPathComponent("\(name).png"))
        }
    }

    @MainActor
    private func element(_ id: String) -> XCUIElement {
        app.descendants(matching: .any).matching(identifier: id).firstMatch
    }

    @MainActor
    private func scrollIntoReach(_ element: XCUIElement, maxSwipes: Int = 8) {
        app.scrollIntoReach(element, maxSwipes: maxSwipes)
    }

    @MainActor
    private func scrollAboveComposer(_ element: XCUIElement) {
        app.scroll(element, above: self.element("comment-composer-field"))
    }

    @MainActor
    private func openProposal(from card: XCUIElement) {
        card.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 1)).withOffset(CGVector(dx: 0, dy: -22)).tap()
    }

    @MainActor
    func testNeedsVote_reviewFromTheCard_voteInTheContent_thenCommentAndReplyInThread() throws {
        launch("needsVote")
        XCTAssertTrue(app.navigationBars["All proposals"].waitForExistence(timeout: 10), "the list never drew")
        let first = element("proposal-card-proposal-1")
        XCTAssertTrue(first.waitForExistence(timeout: 10), "the first vote card never drew")
        XCTAssertTrue(first.label.contains("Needs your vote"), "the card should say it needs a vote: \(first.label)")
        XCTAssertTrue(first.label.contains("Buy Alphabet"), "the card should say which way the trade goes")
        XCTAssertFalse(app.buttons["Yes"].exists, "a card offers no inline Yes")
        XCTAssertFalse(app.buttons["No"].exists, "a card offers no inline No")
        capture("01-all-proposals")

        openProposal(from: first)
        XCTAssertTrue(element("proposal-vote-yes").waitForExistence(timeout: 10), "the proposal never offered Yes")
        XCTAssertTrue(element("proposal-vote-no").exists, "the proposal should offer No")
        XCTAssertTrue(element("proposal-reason").exists, "the thesis block is missing")
        capture("02-proposal-vote")

        castVote("yes")
        XCTAssertTrue(labelled(containing: "Voted Yes").waitForExistence(timeout: 5), "no toast after voting")
        XCTAssertTrue(
            element("proposal-change-vote").waitForExistence(timeout: 5), "the vote section should offer Change")
        XCTAssertFalse(element("proposal-vote-yes").exists, "the Yes button should be gone once voted")
        capture("03-after-vote")

        element("proposal-change-vote").tap()
        XCTAssertTrue(element("proposal-vote-no").waitForExistence(timeout: 5), "Change never offered No")
        castVote("no")
        XCTAssertTrue(labelled(containing: "Changed to No").waitForExistence(timeout: 5), "no toast after changing")

        XCTAssertTrue(element("comment-thread").waitForExistence(timeout: 10), "the thread never drew")
        let quotes = app.staticTexts.matching(NSPredicate(format: "label == %@", "Earnings next week."))
        XCTAssertEqual(quotes.count, 1, "the thesis should be quoted once")
        scrollIntoReach(element("comment-fold-c1"))
        element("comment-fold-c1").tap()
        scrollIntoReach(element("comment-row-c2"))
        XCTAssertTrue(element("comment-row-c2").exists, "the folded reply is missing")
        capture("04-detail-thread")

        postFromTheComposer("Count me in if we cap it at $25.")
        capture("05-comment-posted")

        let reply = element("comment-reply-c1")
        scrollIntoReach(reply)
        reply.tap()
        postFromTheComposer("Agreed, Nvidia next.")
        capture("06-reply-posted")
    }

    @MainActor
    func testOpen_voteSitsInTheContent_andTheBottomHoldsOnlyTheComposer() throws {
        launch("open")
        XCTAssertTrue(element("comment-composer-field").waitForExistence(timeout: 10), "the composer never drew")
        XCTAssertFalse(app.tabBars.firstMatch.exists, "a proposal with a pinned composer shows no tab bar")
        let yes = element("proposal-vote-yes")
        let no = element("proposal-vote-no")
        XCTAssertTrue(yes.waitForExistence(timeout: 10), "Yes never drew")
        XCTAssertTrue(no.exists, "No never drew")
        let before = yes.frame.minY
        XCTAssertEqual(yes.frame.width, no.frame.width, accuracy: 1, "Yes and No should share the row equally")
        XCTAssertEqual(yes.frame.minY, no.frame.minY, accuracy: 1, "Yes and No should sit side by side")
        XCTAssertTrue(
            element("proposal-vote-status").label.contains("of 3 voted"), "votes so far and time left are missing")
        let field = element("comment-composer-field")
        XCTAssertTrue(field.waitForExistence(timeout: 10), "the composer never drew")
        XCTAssertLessThan(yes.frame.maxY, field.frame.minY, "the vote should sit above the composer")
        scrollAboveComposer(yes)
        capture("30-vote-open")

        app.swipeUp()
        XCTAssertLessThan(yes.frame.minY, before, "the vote should scroll with the content, not float")
        XCTAssertTrue(field.isHittable, "the composer should stay reachable at the bottom")
    }

    @MainActor
    func testOpen_atTheLargestTextSize_stacksYesOverNo() throws {
        launch("open", arguments: ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"])
        let yes = element("proposal-vote-yes")
        let no = element("proposal-vote-no")
        XCTAssertTrue(yes.waitForExistence(timeout: 10), "Yes never drew")
        scrollAboveComposer(no)
        XCTAssertLessThan(
            no.frame.maxY, element("comment-composer-field").frame.minY, "No is under the composer")
        XCTAssertLessThan(yes.frame.maxY, no.frame.minY, "Yes and No should stack at accessibility sizes")
        XCTAssertEqual(yes.frame.width, no.frame.width, accuracy: 1, "stacked buttons should match widths")
        capture("34-vote-largest-text")
    }

    @MainActor
    func testVoted_showsYouVotedAndChangeVote() throws {
        launch("votesRecorded")
        let voted = element("proposal-voted")
        XCTAssertTrue(voted.waitForExistence(timeout: 10), "the voted line never drew")
        XCTAssertTrue(voted.label.contains("You voted Yes"), "the voted line should name the ballot: \(voted.label)")
        XCTAssertTrue(element("proposal-change-vote").exists, "Change is missing")
        XCTAssertFalse(element("proposal-vote-yes").exists, "the Yes button should be gone once voted")
        XCTAssertFalse(element("proposal-vote-no").exists, "the No button should be gone once voted")
        scrollAboveComposer(element("proposal-change-vote"))
        capture("31-vote-voted")

        app.buttons["Close"].tap()
        element("proposal-change-vote").tap()
        castVote("no")
        XCTAssertTrue(labelled(containing: "Changed to No").waitForExistence(timeout: 5), "no toast after changing")
    }

    @MainActor
    func testClosed_showsTheResultInPlaceOfButtons() throws {
        launch("rejected")
        let result = element("proposal-result")
        XCTAssertTrue(result.waitForExistence(timeout: 10), "the result never drew")
        let tally = element("proposal-result-tally")
        XCTAssertTrue(tally.exists, "the result tally is missing")
        XCTAssertTrue(tally.label.contains("2 of 3 voted"), "the result should read the tally: \(tally.label)")
        XCTAssertFalse(element("proposal-vote-yes").exists, "a closed proposal must not offer Yes")
        XCTAssertFalse(element("proposal-vote-no").exists, "a closed proposal must not offer No")
        XCTAssertFalse(element("proposal-change-vote").exists, "a closed proposal must not offer Change vote")
        XCTAssertTrue(element("comment-composer-field").exists, "the composer should stay")
        capture("33-vote-closed")
    }

    @MainActor
    func testComposer_whitespaceOnly_keepsPostDisabled() throws {
        launch("open")
        let field = element("comment-composer-field")
        XCTAssertTrue(field.waitForExistence(timeout: 10), "the composer never drew")
        XCTAssertTrue(element("comment-thread").waitForExistence(timeout: 10), "the thread never drew")
        scrollIntoReach(element("comment-row-c1"))
        field.tap()
        field.typeText("   ")

        XCTAssertFalse(element("comment-composer-send").isEnabled, "Post should stay disabled for whitespace")
        XCTAssertTrue(element("comment-row-c1").exists, "the sample thread should be on screen")
        XCTAssertFalse(element("comment-thread-empty").exists, "a thread with comments is not the empty state")
    }

    @MainActor
    func testReadOnlyProposal_showsTallyAndTheViewOnlyLineWithoutVoteButtons() throws {
        launch("readOnly")
        let readOnly = element("proposal-vote-readonly")
        XCTAssertTrue(readOnly.waitForExistence(timeout: 10), "the read-only vote block never drew")
        XCTAssertTrue(readOnly.label.contains("1 yes, 0 no"), "the block reads the wrong tally: \(readOnly.label)")
        XCTAssertTrue(readOnly.label.contains("1 of 3 voted"), "the block should say how many voted: \(readOnly.label)")
        XCTAssertFalse(element("proposal-vote-yes").exists, "a read-only proposal must not offer Yes")
        XCTAssertFalse(element("proposal-vote-no").exists, "a read-only proposal must not offer No")
        XCTAssertFalse(element("proposal-change-vote").exists, "a read-only proposal must not offer Change vote")
    }

    @MainActor
    func testSeeAll_opensTheVotesSheetWithEveryVoter() throws {
        launch("open")
        let status = element("proposal-vote-status")
        XCTAssertTrue(status.waitForExistence(timeout: 10), "the status line never drew")
        scrollAboveComposer(status)
        status.tap()
        XCTAssertTrue(element("proposal-voters").waitForExistence(timeout: 5), "the votes sheet never opened")
        let voters = app.descendants(matching: .any).matching(
            NSPredicate(format: "identifier BEGINSWITH 'proposal-voter-'"))
        XCTAssertEqual(voters.count, 3, "the sheet should list the three voters")
        XCTAssertTrue(
            voters.matching(NSPredicate(format: "label CONTAINS %@", " voted")).firstMatch.exists,
            "no row says who voted")
        capture("07-votes-sheet")
        app.buttons["Close"].tap()
        XCTAssertTrue(element("proposal-vote-yes").waitForExistence(timeout: 5), "Close should return to the proposal")
    }

    @MainActor
    func testAllProposals_switchesBetweenOpenAndClosed() throws {
        launch("allOpen")
        XCTAssertTrue(element("proposal-card-proposal-1").waitForExistence(timeout: 10), "the open card never drew")
        element("proposals-segment-closed").tap()
        XCTAssertTrue(
            app.staticTexts["No closed proposals yet."].waitForExistence(timeout: 5),
            "Closed should say there are none yet")
        XCTAssertFalse(element("proposal-card-proposal-1").exists, "Closed should not list the open card")
        element("proposals-segment-open").tap()
        XCTAssertTrue(element("proposal-card-proposal-1").waitForExistence(timeout: 5), "Open lost its card")
    }

    @MainActor
    func testAllProposals_closedRowsCarryTheirStatusBadge() throws {
        launch("allClosed")
        let pending = element("proposal-row-closed-1")
        XCTAssertTrue(pending.waitForExistence(timeout: 10), "the first closed row never drew")
        XCTAssertTrue(pending.label.contains("Pending"), "the approved row should read Pending: \(pending.label)")
        XCTAssertTrue(element("proposal-row-closed-2").label.contains("Expired"), "the expired row is missing")
        XCTAssertTrue(element("proposal-row-closed-3").label.contains("Blocked"), "the blocked row is missing")
    }

    @MainActor
    func testAllProposals_emptyOffersTheCabalsTab() throws {
        launch("allEmpty")
        XCTAssertTrue(app.staticTexts["No open proposals"].waitForExistence(timeout: 10), "the empty state never drew")
        app.buttons["Choose a proposal"].tap()
        XCTAssertTrue(
            app.navigationBars["All proposals"].waitForNonExistence(timeout: 5),
            "Choose a proposal should leave the list")
    }
}

extension ProposalFeedSampleUITests {
    @MainActor
    private func labelled(containing text: String) -> XCUIElement {
        app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", text)).firstMatch
    }

    @MainActor
    private func postFromTheComposer(_ text: String) {
        let field = element("comment-composer-field")
        XCTAssertTrue(field.waitForExistence(timeout: 5), "the composer never drew")
        field.tap()
        field.typeText(text)
        element("comment-composer-send").tap()
        let posted = element("comment-thread").descendants(matching: .any).matching(
            NSPredicate(format: "identifier BEGINSWITH 'comment-row-' AND label CONTAINS %@", text)
        ).firstMatch
        XCTAssertTrue(posted.waitForExistence(timeout: 10), "\"\(text)\" never reached the thread")
    }

    @MainActor
    private func castVote(_ side: String) {
        let button = element("proposal-vote-\(side)")
        XCTAssertTrue(button.waitForExistence(timeout: 10), "proposal-vote-\(side) never drew")
        scrollAboveComposer(button)
        button.tap()
        XCTAssertTrue(element("proposal-vote-hint").waitForExistence(timeout: 5), "the pick never showed the hold hint")
        button.press(forDuration: 1.0)
    }
}

extension XCUIApplication {
    private static let composerBarPadding: CGFloat = 24

    @MainActor
    fileprivate func scroll(_ element: XCUIElement, above composer: XCUIElement, maxDrags: Int = 6) {
        var drags = 0
        while element.frame.maxY > composer.frame.minY - Self.composerBarPadding && drags < maxDrags {
            let from = windows.firstMatch.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.6))
            let to = windows.firstMatch.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.45))
            from.press(forDuration: 0.1, thenDragTo: to)
            drags += 1
        }
    }
}

nonisolated final class ProposeFlowSampleUITests: XCTestCase {
    @MainActor private var app: XCUIApplication!

    @MainActor
    private func launch(_ scenario: String) {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["-MonacoProposeSample", scenario]
        app.launch()
    }

    @MainActor
    private func element(_ id: String) -> XCUIElement {
        app.descendants(matching: .any).matching(identifier: id).firstMatch
    }

    @MainActor
    private func capture(_ name: String) {
        let shot = XCUIScreen.main.screenshot()
        let attachment = XCTAttachment(screenshot: shot)
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
        if let dir = ProcessInfo.processInfo.environment["MONACO_QA_SCREENSHOT_DIR"], !dir.isEmpty {
            try? shot.pngRepresentation.write(to: URL(fileURLWithPath: dir).appendingPathComponent("\(name).png"))
        }
    }

    @MainActor
    private func waitUntilEnabled(_ element: XCUIElement, timeout: TimeInterval = 10) -> Bool {
        let enabled = expectation(for: NSPredicate(format: "isEnabled == true"), evaluatedWith: element)
        return XCTWaiter().wait(for: [enabled], timeout: timeout) == .completed
    }

    @MainActor
    private func sendFromAmount(preset: String, thesis: String) {
        let chip = app.buttons[preset]
        XCTAssertTrue(chip.waitForExistence(timeout: 5), "the amount step never drew its presets")
        XCTAssertEqual(element("amount-keypad-amount").value as? String, "$0", "the empty figure should read $0")
        chip.tap()
        let next = element("amount-keypad-action")
        XCTAssertTrue(next.waitForExistence(timeout: 5), "no Next button")
        XCTAssertTrue(waitUntilEnabled(next), "Next stayed disabled for a valid amount")
        capture("12-amount")
        next.tap()

        let field = element("propose-review-thesis-field")
        XCTAssertTrue(field.waitForExistence(timeout: 5), "the why page never drew")
        field.tap()
        field.typeText(thesis)
        let send = element("propose-review-send")
        XCTAssertEqual(send.label, "Slide to send to vote")
        capture("14-why")
        send.tap()
        XCTAssertFalse(app.staticTexts["Proposal sent"].waitForExistence(timeout: 2), "a tap sent the proposal")
        send.slideToSend()
        XCTAssertTrue(app.staticTexts["Proposal sent"].waitForExistence(timeout: 5), "no outcome after sending")
        capture("15-sent")
    }

    @MainActor
    func testBuy_threeSteps_sendsToCabal() throws {
        launch("buyList")
        let alphabet = element("propose-buy-stock-GOOGLx")
        XCTAssertTrue(alphabet.waitForExistence(timeout: 10), "the stock list never drew Alphabet")
        for _ in 0..<4 where !alphabet.isHittable { app.swipeUp() }
        capture("11-pick-stock")
        alphabet.tap()
        sendFromAmount(preset: "10%", thesis: "Earnings Thursday.")
    }

    @MainActor
    func testSell_threeSteps_sendsToCabal() throws {
        launch("buyList")
        let sell = element("propose-kind-sell")
        XCTAssertTrue(sell.waitForExistence(timeout: 10), "no Buy and Sell switch")
        sell.tap()
        let alphabet = element("propose-sell-GOOGLx")
        XCTAssertTrue(alphabet.waitForExistence(timeout: 5), "the sell list never drew Alphabet")
        capture("20-sell-pick")
        alphabet.tap()
        sendFromAmount(preset: "50%", thesis: "Take some profit before earnings.")
    }
}

nonisolated final class ProposeFromStockSampleUITests: XCTestCase {
    @MainActor private var app: XCUIApplication!

    @MainActor
    private func launch(_ scenario: String) {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["-MonacoProposeSample", scenario]
        app.launch()
    }

    @MainActor
    private func element(_ id: String) -> XCUIElement {
        app.descendants(matching: .any).matching(identifier: id).firstMatch
    }

    @MainActor
    func testStockEntry_reachesTheAmountStepWithTheCash() throws {
        launch("amount")
        let source = element("amount-keypad-source")
        XCTAssertTrue(source.waitForExistence(timeout: 10), "the amount step never drew")
        let cash = expectation(for: NSPredicate(format: "label CONTAINS ' has $'"), evaluatedWith: source)
        XCTAssertEqual(XCTWaiter().wait(for: [cash], timeout: 10), .completed, "no cash: \(source.label)")
    }
}
