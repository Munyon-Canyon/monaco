import MonacoCore
import SwiftUI
import Testing

@testable import Monaco

@MainActor
struct ProposeReviewThesisTests {
    private let detents: [PresentationDetent] = [.medium, .large]

    @Test func theReviewSheetStaysAtHalf() {
        #expect(MonacoSheetDetents.review.detents(fittedHeight: 0) == [.medium])
    }

    @Test func aDraggedDetentWins() {
        let dragged = MonacoSheetDetents.selected(chosen: .large, in: detents, dynamicTypeSize: .large)
        #expect(dragged == .large)
    }

    @Test func accessibilitySizesOpenAtFullHeight() {
        let resting = MonacoSheetDetents.selected(chosen: nil, in: detents, dynamicTypeSize: .accessibility1)
        #expect(resting == .large)
    }

    @Test func theCounterIsReadAsWords() {
        #expect(ProposeReviewScreen.counterSpeech("197 / 280") == "197 of 280 characters")
    }

    @Test func theHintSaysOptionalAndTheLimit() {
        #expect(ProposeReviewScreen.thesisHint == "Optional. Up to 280 characters.")
    }
}
