import Testing

@testable import Monaco

@MainActor
struct CabalComingSlotsTests {
    @Test func theComingSlotsAreLive() {
        let slots: [any CabalSection.Type] = [
            CabalPotSlot.self, CabalTreasuryTabSlot.self,
            CabalPauseSlot.self,
        ]
        #expect(slots.allSatisfy { $0.isLive })
    }
}
