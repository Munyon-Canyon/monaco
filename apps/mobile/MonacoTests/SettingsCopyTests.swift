import Foundation
import Testing

@testable import Monaco

@MainActor
struct SettingsCopyTests {
    @Test func theRouteOpensTheSettingsScreen() {
        #expect(SettingsRoute().destination() is SettingsView)
    }

    @Test func everyRowIsReachableFromSettingsOrPrivacyOnce() {
        let shown = (SettingsRow.groups + SettingsRow.privacyGroups).flatMap { $0 }
        #expect(shown.count == SettingsRow.allCases.count)
        #expect(Set(shown) == Set(SettingsRow.allCases))
    }

    @Test func contactSupportOpensAMailLinkToTheSupportAddress() {
        #expect(SettingsRow.groups.joined().contains(.contactSupport))
        #expect(SettingsRow.contactSupport.identifier == "settings-contact-support")
        #expect(SettingsCopy.supportURL.absoluteString == "mailto:support@monacolabs.xyz?subject=Monaco%20support")
    }

    @Test func analyticsSharingIsOnUntilTheMemberTurnsItOff() throws {
        let suite = "analytics-consent-\(UUID().uuidString)"
        let defaults = try #require(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }
        #expect(AnalyticsConsent.isSharing(in: defaults))
        defaults.set(false, forKey: AnalyticsConsent.key)
        #expect(!AnalyticsConsent.isSharing(in: defaults))
        defaults.set(true, forKey: AnalyticsConsent.key)
        #expect(AnalyticsConsent.isSharing(in: defaults))
    }

    @Test func theSignOutPanelCopy() {
        #expect(SettingsCopy.signOutTitle == "Sign out of Monaco?")
        #expect(
            SettingsCopy.signOutMessage
                == "You can sign back in with your existing account. This does not withdraw funds or leave your cabals."
        )
    }

    @Test func theBlockedPeopleRowOpensItsScreen() {
        #expect(BlockedPeopleRoute().destination() is BlockedPeopleView)
    }

    @Test func theFooterNamesTheReleaseAndTheBuild() {
        let info: [String: Any] = ["CFBundleShortVersionString": "1.4", "CFBundleVersion": "212"]
        #expect(SettingsCopy.version(info: info) == "Monaco 1.4 (212)")
    }
}
