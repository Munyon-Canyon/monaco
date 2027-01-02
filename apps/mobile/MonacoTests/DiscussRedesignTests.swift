import Foundation
import SwiftUI
import Testing

@testable import Monaco

@MainActor
struct CommentThreadLayoutTests {
    @Test func aFoldLinesUpWithTheWordsOfTheReplyAboveIt() {
        #expect(
            CommentThreadLayout.textLeading == MonacoTheme.Space.gutter + CommentThreadLayout.avatarSize
                + MonacoTheme.Space.sm)
    }

    @Test func replyGivesBackOnlyTheSpaceItsWordLeaves() {
        #expect(CommentRowMetrics.replyOverhang(lineHeight: 18) == 13)
        #expect(CommentRowMetrics.replyOverhang(lineHeight: 44) == 0)
        #expect(CommentRowMetrics.replyOverhang(lineHeight: 60) == 0)
    }
}
