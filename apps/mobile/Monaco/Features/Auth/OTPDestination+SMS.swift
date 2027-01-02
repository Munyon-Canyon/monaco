import MonacoCore
import SwiftUI

extension OTPDestination {
    static let sms = OTPDestination(
        channel: .sms,
        title: "What\u{2019}s your\nnumber?",
        invalidHint: "Enter your full mobile number.",
        switchLabel: "Use phone number",
        addressFieldIdentifier: "smsPhoneField",
        identifierPrefix: "sms",
        normalize: { $1.number($0)?.value }
    )
}

/// How a number reads back once a code has gone to it.
///
/// A North American number reads "+1 555 123 4567": the shape the field's own hint asks for, with
/// the country code that says it went to the right country. Any other number reads in its E.164
/// form, because where its spaces go depends on a country this app does not look up.
enum PhoneReadBack {
    nonisolated static func format(_ e164: String) -> String {
        let digits = e164.dropFirst()
        guard e164.hasPrefix("+1"),
            digits.count == 11,
            digits.allSatisfy({ $0.isASCII && $0.isNumber })
        else { return e164 }
        let national = Array(digits.dropFirst())
        return "+1 \(String(national[0..<3])) \(String(national[3..<6])) \(String(national[6..<10]))"
    }
}
