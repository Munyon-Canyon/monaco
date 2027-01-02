import SwiftUI

extension OTPDestination {
    static let email = OTPDestination(
        channel: .email,
        title: "What\u{2019}s your\nemail?",
        invalidHint: "Enter an email address, like you@example.com.",
        switchLabel: "Use email",
        addressFieldIdentifier: "emailAddressField",
        identifierPrefix: "email",
        normalize: { email, _ in OTPDestination.normalizedEmail(email) }
    )

    private nonisolated static func normalizedEmail(_ input: String) -> String? {
        let trimmed = input.trimmingCharacters(in: .whitespacesAndNewlines)
        let parts = trimmed.split(separator: "@", omittingEmptySubsequences: false)
        guard parts.count == 2, !parts[0].isEmpty, parts[1].contains("."), !parts[1].hasSuffix(".") else {
            return nil
        }
        return trimmed
    }
}
