import SwiftUI
import Testing

@testable import Monaco

struct ChatSampleDraftTests {
    #if DEBUG
    @Test func theArgumentDoesNothingInRelease() {
        #expect(ChatComposerSeed.draft(arguments: [ChatSampleDraft.flag, "nvda"], isDebugBuild: false) == "")
    }
    #else
    @Test func theArgumentDoesNothingInRelease() {
        #expect(ChatComposerSeed.draft(arguments: ["-MonacoChatSampleDraft", "nvda"], isDebugBuild: false) == "")
    }
    #endif
}
