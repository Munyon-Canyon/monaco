import Foundation
import MonacoAPI
import MonacoCore
import XCTest

final class CashOutAmountRuleTests: XCTestCase {
    private let floor: Int64 = 100_000
    private let slice: Int64 = 50_000_000

    private func verdict(_ entered: Int64) -> CashOutAmountRule.Verdict {
        CashOutAmountRule.verdict(enteredMicros: entered, sliceMicros: slice, minimumMicros: floor)
    }

    func testAPartialSaleThatLeavesAWorkableRemainderSellsTheTypedDollars() {
        XCTAssertEqual(verdict(20_000_000), .ok)
        XCTAssertEqual(CashOutAmountRule.sale(for: .ok, enteredMicros: 20_000_000), .usdc(20_000_000))
        XCTAssertEqual(
            CashOutAmountRule.submitTitle(for: .ok, enteredMicros: 20_000_000, sliceMicros: slice), "Cash out $20")
    }

    func testNothingTypedIsNotASale() {
        XCTAssertEqual(verdict(0), .noAmount)
        XCTAssertFalse(CashOutAmountRule.Verdict.noAmount.maySubmit)
        XCTAssertNil(CashOutAmountRule.problem(for: .noAmount, minimumMicros: floor))
        XCTAssertEqual(CashOutAmountRule.submitTitle(for: .noAmount, enteredMicros: 0, sliceMicros: slice), "Cash out")
    }

    func testUnderTheFloorIsTooSmall() {
        XCTAssertEqual(verdict(50_000), .belowMinimum)
        XCTAssertFalse(CashOutAmountRule.Verdict.belowMinimum.maySubmit)
        XCTAssertEqual(
            CashOutAmountRule.problem(for: .belowMinimum, minimumMicros: floor), "The minimum is $0.10.")
        XCTAssertEqual(CashOutAmountRule.tooSmall, "Too small to cash out")
        XCTAssertNil(CashOutAmountRule.sale(for: .belowMinimum, enteredMicros: 50_000))
    }

    func testOverTheSliceIsRefusedWithoutAProblemLine() {
        XCTAssertEqual(verdict(slice + 1), .overSlice)
        XCTAssertFalse(CashOutAmountRule.Verdict.overSlice.maySubmit)
        XCTAssertNil(CashOutAmountRule.problem(for: .overSlice, minimumMicros: floor))
        XCTAssertNil(CashOutAmountRule.sale(for: .overSlice, enteredMicros: slice + 1))
    }

    func testAnAmountThatStrandsDustIsPromotedToTheWholeSlice() {
        let entered = slice - (floor - 1)
        let promoted = verdict(entered)

        XCTAssertEqual(promoted, .sellsWholeSlice)
        XCTAssertEqual(CashOutAmountRule.sale(for: promoted, enteredMicros: entered), .all)
        XCTAssertEqual(
            CashOutAmountRule.effectiveMicros(for: promoted, enteredMicros: entered, sliceMicros: slice), slice)
        XCTAssertEqual(
            CashOutAmountRule.submitTitle(for: promoted, enteredMicros: entered, sliceMicros: slice), "Cash out $50")
        XCTAssertEqual(
            CashOutAmountRule.line(
                for: promoted, enteredMicros: entered, sliceMicros: slice, minimumMicros: floor, cabalName: "AC Capital"
            ),
            "That leaves less than $0.10, so this cashes out all of it")
    }

    func testARemainderExactlyAtTheFloorStaysPartial() {
        XCTAssertEqual(verdict(slice - floor), .ok)
        XCTAssertEqual(
            CashOutAmountRule.line(
                for: .ok, enteredMicros: slice - floor, sliceMicros: slice, minimumMicros: floor,
                cabalName: "AC Capital"),
            "You have $50 in AC Capital")
    }

    func testAFractionalSliceReadsWhatAllFills() {
        let fractional: Int64 = 12_345_678
        let all: Int64 = 12_340_000
        let whole = CashOutAmountRule.verdict(enteredMicros: all, sliceMicros: fractional, minimumMicros: floor)

        XCTAssertEqual(
            CashOutAmountRule.line(
                for: .ok, enteredMicros: 1_000_000, sliceMicros: fractional, minimumMicros: floor,
                cabalName: "AC Capital"),
            "You have $12.34 in AC Capital")
        XCTAssertEqual(whole, .sellsWholeSlice)
        XCTAssertEqual(
            CashOutAmountRule.line(
                for: whole, enteredMicros: all, sliceMicros: fractional, minimumMicros: floor, cabalName: "AC Capital"),
            "You have $12.34 in AC Capital")
        XCTAssertEqual(
            CashOutAmountRule.submitTitle(for: whole, enteredMicros: all, sliceMicros: fractional), "Cash out $12.34")
        XCTAssertEqual(CashOutAmountRule.sale(for: whole, enteredMicros: all), .all)
    }

    func testTypingJustUnderTheSliceExplainsWhyTheButtonFlips() {
        let slice: Int64 = 10_500_000
        let entered: Int64 = 9_750_000
        let flipped = CashOutAmountRule.verdict(enteredMicros: entered, sliceMicros: slice, minimumMicros: 1_000_000)

        XCTAssertEqual(flipped, .sellsWholeSlice)
        XCTAssertEqual(
            CashOutAmountRule.line(
                for: flipped, enteredMicros: entered, sliceMicros: slice, minimumMicros: 1_000_000,
                cabalName: "AC Capital"),
            "That leaves less than $1.00, so this cashes out all of it")
        XCTAssertEqual(
            CashOutAmountRule.submitTitle(for: flipped, enteredMicros: entered, sliceMicros: slice), "Cash out $10.50")
    }

    func testTheLineSaysTheMinimumOrThatOnlyAllIsPossible() {
        XCTAssertEqual(
            CashOutAmountRule.line(
                for: .belowMinimum, enteredMicros: 50_000, sliceMicros: slice, minimumMicros: floor,
                cabalName: "AC Capital"), "The minimum is $0.10.")
        XCTAssertEqual(
            CashOutAmountRule.line(
                for: .sellsWholeSlice, enteredMicros: 40_000, sliceMicros: 40_000, minimumMicros: floor,
                cabalName: "AC Capital"), CashOutAmountRule.onlyAllMessage)
    }

    func testTheWholeSliceIsAFullExit() {
        XCTAssertEqual(verdict(slice), .sellsWholeSlice)
    }

    func testASliceUnderTheFloorCanOnlyBeCashedOutWhole() {
        XCTAssertTrue(CashOutAmountRule.sliceIsBelowMinimum(sliceMicros: 50_000, minimumMicros: floor))
        XCTAssertFalse(CashOutAmountRule.sliceIsBelowMinimum(sliceMicros: floor, minimumMicros: floor))
        XCTAssertEqual(
            CashOutAmountRule.verdict(enteredMicros: 50_000, sliceMicros: 50_000, minimumMicros: floor),
            .sellsWholeSlice)
        XCTAssertEqual(
            CashOutAmountRule.verdict(enteredMicros: 20_000, sliceMicros: 50_000, minimumMicros: floor), .belowMinimum)
        XCTAssertEqual(
            CashOutAmountRule.verdict(enteredMicros: 60_000, sliceMicros: 50_000, minimumMicros: floor), .overSlice)
        XCTAssertEqual(
            CashOutAmountRule.verdict(enteredMicros: 0, sliceMicros: 50_000, minimumMicros: floor), .noAmount)
    }

    func testAZeroValueSliceStillLeavesWhenTheMemberHoldsShares() {
        XCTAssertEqual(
            CashOutAmountRule.verdict(enteredMicros: 0, sliceMicros: 0, minimumMicros: floor), .sellsWholeSlice)
        XCTAssertEqual(
            CashOutAmountRule.verdict(enteredMicros: 0, sliceMicros: 0, minimumMicros: floor, holdsShares: false),
            .noAmount)
        let preview = CashOutPreview(sliceMicros: 0, shareUnits: 10, minMicros: floor, pause: nil)
        XCTAssertTrue(preview.hasStake)
        XCTAssertTrue(preview.needsLeaveConfirmation(enteredMicros: preview.entered(typedMicros: 0)))
        XCTAssertEqual(CashOutAmountRule.leavePrompt(sliceMicros: 0), "Your share is worth $0.00. Leave anyway?")
        let none = CashOutPreview(sliceMicros: 0, shareUnits: 0, minMicros: floor, pause: nil)
        XCTAssertFalse(none.hasStake)
        XCTAssertFalse(none.canOnlyCashOutAll)
    }

    func testOnlyAWholeSliceUnderTheFloorAsksBeforeLeaving() {
        let small = CashOutPreview(sliceMicros: 40_000, shareUnits: 4, minMicros: floor, pause: nil)
        XCTAssertTrue(small.needsLeaveConfirmation(enteredMicros: 40_000))
        XCTAssertFalse(small.needsLeaveConfirmation(enteredMicros: 20_000))
        XCTAssertEqual(CashOutAmountRule.leavePrompt(sliceMicros: 40_000), "Your share is worth $0.04. Leave anyway?")

        let atFloor = CashOutPreview(sliceMicros: floor, shareUnits: 4, minMicros: floor, pause: nil)
        XCTAssertFalse(atFloor.needsLeaveConfirmation(enteredMicros: floor))
        let large = CashOutPreview(sliceMicros: slice, shareUnits: 4, minMicros: floor, pause: nil)
        XCTAssertFalse(large.needsLeaveConfirmation(enteredMicros: slice))
        XCTAssertEqual(large.entered(typedMicros: 7), 7)
    }

    func testTheSaleEncodesAsAllOrUSDCMicros() throws {
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.sortedKeys]

        let all = try encoder.encode(CashOutAmountRule.Sale.all.request)
        let dollars = try encoder.encode(CashOutAmountRule.Sale.usdc(1_000_000).request)

        XCTAssertEqual(String(decoding: all, as: UTF8.self), #"{"all":true}"#)
        XCTAssertEqual(String(decoding: dollars, as: UTF8.self), #"{"usdc_micros":"1000000"}"#)
    }
}
