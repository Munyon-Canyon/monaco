import XCTest

enum CabalsInfoAndMembersJourney {
    static let id = "cabals/info-and-members"
    static let version = 6

    static let screenTimeout: TimeInterval = 15

    struct Seed {
        let cabalName: String
        let creatorID: String
        let memberID: String
        let memberName: String

        static func handedOff() throws -> Seed {
            Seed(
                cabalName: try JourneyHandoff.read("cabalName"),
                creatorID: try JourneyHandoff.read("creatorID"),
                memberID: try JourneyHandoff.read("memberID"),
                memberName: try JourneyHandoff.read("memberName"))
        }
    }

    static func recorder() -> JourneyRecorder {
        JourneyRecorder(journey: id, version: version)
    }

    static func waitForLabel(_ element: XCUIElement, containing text: String, timeout: TimeInterval) -> Bool {
        JoinJourney.waitForLabel(element, containing: text, timeout: timeout)
    }

    static func membersTab(_ app: XCUIApplication, seed: Seed, recorder: JourneyRecorder) {
        recorder.step("S1.1", "open the cabal on About") {
            app.openCabal(named: seed.cabalName, tab: "about", step: "S1.1")
        }

        recorder.step("S1.2", "read the members") {
            XCTAssertTrue(app.element("cabal-members").waitForExistence(timeout: 10), "S1.2: no members on About")
            let creator = app.element("cabal-member-\(seed.creatorID)")
            app.scrollIntoReach(creator)
            XCTAssertTrue(creator.waitForExistence(timeout: 10), "S1.2: no row for the creator")
            for word in ["You", "Creator"] {
                XCTAssertTrue(creator.label.contains(word), "S1.2: the creator's row reads '\(creator.label)'")
            }
            let member = app.element("cabal-member-\(seed.memberID)")
            XCTAssertTrue(member.waitForExistence(timeout: 10), "S1.2: no row for \(seed.memberName)")
            XCTAssertTrue(
                member.label.contains(seed.memberName), "S1.2: the member's row reads '\(member.label)'")
        }

        recorder.step("S1.3", "View all opens Members") {
            openMembers(app, step: "S1.3")
        }
    }

    static func openMembers(_ app: XCUIApplication, step: String) {
        let seeAll = app.element("cabal-members-see-all")
        app.scrollIntoReach(seeAll)
        XCTAssertTrue(
            waitForLabel(seeAll, containing: "View all 2", timeout: 10), "\(step): the link does not read View all 2")
        seeAll.tap()
        XCTAssertTrue(
            app.navigationBars["Members"].waitForExistence(timeout: screenTimeout), "\(step): Members did not open")
        XCTAssertTrue(app.element("members-list").waitForExistence(timeout: 10), "\(step): no members-list")
    }

    static func voterAction(_ app: XCUIApplication, seed: Seed, step: String) -> XCUIElement {
        let member = app.element("cabal-member-\(seed.memberID)")
        XCTAssertTrue(member.waitForExistence(timeout: 10), "\(step): no row for \(seed.memberName)")
        member.press(forDuration: 1)
        let action = app.buttons["cabal-voters-propose-voter"]
        XCTAssertTrue(action.waitForExistence(timeout: 5), "\(step): the row's menu has no voter action")
        return action
    }

    static func makeAVoter(_ app: XCUIApplication, seed: Seed, recorder: JourneyRecorder) {
        recorder.step("S2.1", "the member's row offers to make a voter") {
            let action = voterAction(app, seed: seed, step: "S2.1")
            XCTAssertEqual(action.label, "Propose making a voter", "S2.1: the action reads '\(action.label)'")
        }

        recorder.step("S2.2", "open the proposal sheet") {
            app.buttons["cabal-voters-propose-voter"].tap()
            let words = app.element("cabal-rule-proposal-words")
            XCTAssertTrue(words.waitForExistence(timeout: 10), "S2.2: the proposal sheet did not open")
            XCTAssertTrue(
                words.label.contains("Make \(seed.memberName) a voter"), "S2.2: the sheet reads '\(words.label)'")
        }

        recorder.step("S2.3", "send the proposal") {
            app.buttons["cabal-rule-proposal-propose"].tap()
            JoinJourney.waitForToast(app, "Proposed. Your cabal votes on it.", step: "S2.3")
        }

        recorder.step("S2.4", "vote Yes on the proposal") {
            app.tapBack()
            app.openCabalTab("portfolio", step: "S2.4")
            let card = app.descendants(matching: .any)
                .matching(NSPredicate(format: "identifier BEGINSWITH 'cabal-open-proposal-open-'")).firstMatch
            XCTAssertTrue(card.waitForExistence(timeout: 15), "S2.4: no open proposal on Portfolio")
            card.tap()
            app.pickAndHold("yes", step: "S2.4")
            JoinJourney.waitForToast(app, "Voted Yes.", step: "S2.4")
            app.dismissPushPrePromptIfShown(timeout: 8)
        }

        recorder.step("S2.5", "the member's row offers to remove the voter") {
            app.tapBack()
            app.openCabalTab("about", step: "S2.5")
            openMembers(app, step: "S2.5")
            let action = voterAction(app, seed: seed, step: "S2.5")
            XCTAssertTrue(
                waitForLabel(action, containing: "Propose removing as voter", timeout: 20),
                "S2.5: \(seed.memberName) is not a voter after the proposal passed: '\(action.label)'")
        }
    }
}
