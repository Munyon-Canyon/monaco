import MonacoCore
import Testing

@testable import Monaco

@MainActor
struct ProfileIdentityTests {
    @Test func theFullScreenErrorNeedsAFailedReadAndNoCardToKeep() {
        #expect(!ProfileScreen.showsLoadFailure(model: nil))
    }

    @Test func theRowsFollowTheDesignOrder() {
        let names = ProfileScreen.sections.map { String(describing: $0) }
        #expect(names == ["ProfileIdentitySlot", "ProfileTabsSlot"])
    }
}
