import MonacoAPI
import MonacoCore
import Testing

@testable import Monaco

@MainActor
struct ProfileTabsTests {
    @Test func theHarnessScenariosResolve() {
        for name in [
            "tabsUnvalued", "tabsStale", "tabsSettling", "tabsActivity", "tabsEmpty", "tabsError", "race",
            "raceAlone", "followers", "following",
        ] {
            #expect(ProfileSampleScenario.matching(["-MonacoProfileSample", name]) != nil, "\(name)")
        }
    }

    @Test func inviteRowsKeepTheirIdentifier() throws {
        let rows = ProfileCabalRows.make(cabals: [], portfolio: nil, invites: [.sample])
        guard case .invited(let invite) = try #require(rows.first) else {
            Issue.record("want an invitation")
            return
        }
        #expect(ProfileCabalRowView(invite: invite, isLast: true).identifier == "profile-invite-row-\(invite.cabalID)")
    }
}
