import CoreGraphics
import Testing

@testable import Monaco

@MainActor
struct MonacoSlideToSendTests {
    private static let width: CGFloat = 370

    @Test func aShortSlideDoesNotSend() {
        let travel = MonacoSlideToSend.travel(translation: 200, width: Self.width)
        #expect(!MonacoSlideToSend.commits(travel: travel, width: Self.width))
    }

    @Test func aFullSlideSendsAndTheDomeStaysInsideTheTrack() {
        let travel = MonacoSlideToSend.travel(translation: 900, width: Self.width)
        #expect(travel + MonacoTheme.Size.slideDome + 2 * MonacoSlideToSend.inset == Self.width)
        #expect(MonacoSlideToSend.commits(travel: travel, width: Self.width))
    }

    @Test func aBackwardDragOrAnUnmeasuredTrackNeverSends() {
        #expect(MonacoSlideToSend.travel(translation: -50, width: Self.width) == 0)
        #expect(!MonacoSlideToSend.commits(travel: 0, width: 0))
    }
}
