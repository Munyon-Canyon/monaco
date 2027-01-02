import MonacoCore
import SwiftUI
import Testing
import UIKit

@testable import Monaco

@MainActor
struct CashOutViewTests {
    @Test func theRouteOpensTheCashOutScreen() {
        let view: Any = CashOutRoute(cabalID: "c").destination()
        #expect((view as? CashOutView)?.cabalID == "c")
    }

    @Test func aSliceUnderTheMinimumCanOnlyCashOutAllAndAsksFirst() {
        let preview = CashOutPreview(sliceMicros: 95_000, shareUnits: 95_000, minMicros: 100_000, pause: nil)
        #expect(CashOutContent.canEnterAmount(preview))
        #expect(preview.canOnlyCashOutAll)
        #expect(preview.entered(typedMicros: 0) == 95_000)
        #expect(preview.needsLeaveConfirmation(enteredMicros: 95_000))
        #expect(CashOutAmountRule.leavePrompt(sliceMicros: 95_000) == "Your share is worth $0.09. Leave anyway?")
    }

    @Test func theNotePointsAtNoQuoteTheScreenDoesNotShow() {
        let copy = (CashOutNoteCopy.proceeds + CashOutNoteCopy.destination).lowercased()
        #expect(!copy.contains("quote"))
        #expect(!copy.contains("estimate"))
        #expect(copy.contains("can change what you receive"))
        #expect(copy.contains("known when"))
        #expect(copy.contains("stay in the cabal"))
    }

    @Test func reopeningCashOutShowsTheRunningJobAndAStartedJobWins() {
        let running = CashOutJob(id: "r", cabalID: "c", status: .selling, payoutMicros: 5_000_000, resultCode: nil)
        let started = CashOutJob(id: "s", cabalID: "c", status: .started, payoutMicros: 7_000_000, resultCode: nil)
        #expect(CashOutContent.shownJob(started: nil, running: running)?.id == "r")
        #expect(CashOutContent.shownJob(started: started, running: running)?.id == "s")
        #expect(CashOutContent.shownJob(started: nil, running: nil) == nil)
    }

    @Test(.timeLimit(.minutes(1))) func reopeningDuringARunningCashOutDrawsItsProgressNotAFreshForm() async throws {
        try AccessibilityTree.setAutomation(enabled: true)
        defer { try? AccessibilityTree.setAutomation(enabled: false) }
        let running = CashOutJob(id: "r", cabalID: "c", status: .selling, payoutMicros: 5_000_000, resultCode: nil)
        let window = try ProposalTestWindow.hosting(RunningCashOutHost(running: running))
        defer { window.isHidden = true }
        await ProposalTestWindow.until { AccessibilityTree.labels(in: window).contains("Cash-out requested") }
        for _ in 0..<100 { await Task.yield() }
        let labels = AccessibilityTree.labels(in: window)
        let ids = Set(AccessibilityTree.identifiers(in: window))
        #expect(labels.contains("Cash-out requested"), "\(labels)")
        #expect(!ids.contains("cash-out-loading") && !ids.contains("amount-keypad-screen"), "\(ids)")
    }

    @Test(.timeLimit(.minutes(1))) func aFailedCashOutSaysWhereTheShareIsAndOffersARetry() async throws {
        try AccessibilityTree.setAutomation(enabled: true)
        defer { try? AccessibilityTree.setAutomation(enabled: false) }
        let job = CashOutJob(id: "r", cabalID: "c", status: .selling, payoutMicros: 5_000_000, resultCode: nil)
        let failed = CashOutNotice(jobID: "r", message: "", isSuccess: false)
        let window = try ProposalTestWindow.hosting(RunningCashOutHost(running: job, notice: failed))
        defer { window.isHidden = true }
        await ProposalTestWindow.until { AccessibilityTree.labels(in: window).contains(MoneyFailure.title) }
        let labels = AccessibilityTree.labels(in: window)
        #expect(labels.contains("Your share is still in Big Ballers."), "\(labels)")
        #expect(AccessibilityTree.identifiers(in: window).contains("money-failure-retry"))
    }

    @Test func aPausedCabalOffersNoAmountEntryOrSubmitBar() {
        let pause = CabalPause(cause: .ops)
        let open = CashOutPreview(sliceMicros: 10_500_000, shareUnits: 1, minMicros: 1_000_000, pause: nil)
        let paused = CashOutPreview(sliceMicros: 10_500_000, shareUnits: 1, minMicros: 1_000_000, pause: pause)
        #expect(CashOutContent.canEnterAmount(open))
        #expect(!CashOutContent.canEnterAmount(paused))
    }
}

private struct RunningCashOutHost: View {
    let running: CashOutJob
    var notice: CashOutNotice?
    @State private var amountText = ""

    var body: some View {
        CashOutContent(
            model: nil, cabalName: "Big Ballers", runningJob: running, settledNotice: notice,
            amountText: $amountText, onSubmit: {}, onFund: {})
    }
}
