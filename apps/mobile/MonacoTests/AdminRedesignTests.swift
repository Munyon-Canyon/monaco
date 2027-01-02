import Foundation
import MonacoCore
import Testing

@testable import Monaco

/// The rules on the Start a cabal screen: each choice carries a caption that says what it
/// means, in the words a member uses.
@MainActor
struct CabalRulesCopyTests {
    /// The server still gets the values it validates; only the words changed.
    @Test func theRulesStillSendTheServersValues() {
        #expect(CabalVoterMode.everyone.rawValue == "all")
        #expect(CabalVoterMode.picked.rawValue == "list")
        #expect(CabalThreshold.majority.rawValue == "majority")
        #expect(CabalThreshold.unanimous.rawValue == "unanimous")
        #expect(CabalProposalExpiry.oneDay.rawValue == 86_400)
    }
}
