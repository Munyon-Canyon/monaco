import XCTest

enum MoneyCashOutJourney {
    static let id = "money/cash-out"
    static let version = 7

    static let screenTimeout: TimeInterval = 15

    static func recorder() -> JourneyRecorder {
        JourneyRecorder(journey: id, version: version)
    }

    static func cabal(run: String) -> String { "QA cash out \(run)" }

    static func cashOut(_ app: XCUIApplication, run: String, recorder: JourneyRecorder) {
        let name = cabal(run: run)

        recorder.step("S1.1", "the account balance shows the run's funds") {
            app.tab("Home").tap()
            let balance = app.element("platform-balance-value")
            XCTAssertTrue(balance.waitForExistence(timeout: 60), "S1.1: no account balance on Home within 60 s")
            let deadline = Date().addingTimeInterval(60)
            let reading = { MoneyDepositJourney.balanceReading(balance) }
            while (reading().isEmpty || reading().contains("$0.00")) && Date() < deadline {
                RunLoop.current.run(until: Date().addingTimeInterval(0.5))
            }
            XCTAssertFalse(
                reading().isEmpty || reading().contains("$0.00"),
                "S1.1: the account balance reads \(reading()): fund A from the Phantom agent wallet first"
            )
        }

        recorder.step("S1.2", "open Cash out") {
            JoinJourney.openBySearch(app, name, step: "S1.2")
            app.openCabalTab("Treasury")
            let action = app.element("cabal-treasury-cash-out")
            XCTAssertTrue(action.waitForExistence(timeout: screenTimeout), "S1.2: no Cash out action")
            action.tap()
            XCTAssertTrue(
                app.element("amount-keypad-screen").waitForExistence(timeout: 10), "S1.2: no Cash out screen")
            for chip in ["25%", "50%", "75%", "All"] {
                XCTAssertTrue(app.buttons["amount-keypad-preset-\(chip)"].exists, "S1.2: no \(chip) chip")
            }
            JoinJourney.snap(app, "S1-A-cash-out")
        }

        recorder.step("S1.3", "the line reads the share's worth") {
            XCTAssertTrue(
                JoinJourney.waitForLabel(app.element("amount-keypad-line"), containing: "You have $", timeout: 10),
                "S1.3: the line does not read You have $… (known failure, #657)"
            )
        }

        recorder.step("S1.4", "pick 25%") {
            app.buttons["amount-keypad-preset-25%"].tap()
            let submit = app.buttons["amount-keypad-action"]
            XCTAssertTrue(
                JoinJourney.waitForLabel(submit, containing: "Cash out $", timeout: 5),
                "S1.4: the submit reads \(submit.label) (known failure, #657)"
            )
            XCTAssertTrue(submit.isEnabled, "S1.4: the submit is disabled (known failure, #657)")
        }

        recorder.step("S1.5", "cash out") {
            app.buttons["amount-keypad-action"].tap()
            XCTAssertTrue(
                app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH 'Cashing out $'"))
                    .firstMatch.waitForExistence(timeout: 10),
                "S1.5: no Cashing out toast (known failure, #657 and #653)"
            )
            XCTAssertTrue(
                app.element("cash-out-progress").waitForExistence(timeout: 10), "S1.5: no cash-out outcome")
        }
    }

    static func withdraw(_ app: XCUIApplication, refundAddress: String, recorder: JourneyRecorder) {
        recorder.step("S2.1", "withdraw everything from Settings") {
            MoneyWithdrawJourney.withdrawAll(
                app, to: refundAddress, recorder: MoneyWithdrawJourney.recorder())
        }
    }
}
