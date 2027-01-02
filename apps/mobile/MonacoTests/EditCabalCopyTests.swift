import MonacoCore
import Testing

@testable import Monaco

@MainActor
struct EditCabalCopyTests {
    @Test func saveStaysOffForNamesTheServerRefuses() {
        #expect(CreateCabalForm(name: "ab").nameProblem != nil)
        #expect(CreateCabalForm(name: String(repeating: "a", count: 41)).nameProblem != nil)
        #expect(CreateCabalForm(name: "abc").nameProblem == nil)
        #expect(CreateCabalForm(name: String(repeating: "a", count: 40)).nameProblem == nil)
    }
}
