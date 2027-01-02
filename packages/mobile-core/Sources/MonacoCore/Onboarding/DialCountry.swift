import Foundation

public struct DialCountry: Hashable, Identifiable, Sendable {
    public let region: String
    public let code: String

    public var id: String { region }

    public static let unitedStates = DialCountry(region: "US", code: "1")

    public static let all: [DialCountry] =
        table
        .split(whereSeparator: \.isWhitespace)
        .map { entry in
            DialCountry(region: String(entry.prefix(2)), code: String(entry.dropFirst(2)))
        }

    public static func listed(locale: Locale = .current) -> [DialCountry] {
        let rest = all.filter { $0 != unitedStates }
        return [unitedStates]
            + rest.sorted { $0.name(locale: locale).localizedCompare($1.name(locale: locale)) == .orderedAscending }
    }

    public var flag: String {
        let base: UInt32 = 0x1F1E6 - 0x41
        return String(String.UnicodeScalarView(region.unicodeScalars.compactMap { Unicode.Scalar(base + $0.value) }))
    }

    public func name(locale: Locale = .current) -> String {
        locale.localizedString(forRegionCode: region) ?? region
    }

    public func number(_ input: String) -> E164PhoneNumber? {
        if code == "1" { return E164PhoneNumber(input) }
        if let digits = Self.international(input) { return E164PhoneNumber("+" + digits) }
        return E164PhoneNumber("+" + code + withoutTrunkPrefix(Self.digits(input)))
    }

    public func following(_ input: String) -> DialCountry {
        guard let digits = Self.international(input) else { return self }
        let matches = Self.all.filter { digits.hasPrefix($0.code) }
        guard let longest = matches.map(\.code.count).max() else { return self }
        if code.count == longest, digits.hasPrefix(code) { return self }
        return matches.first { $0.code.count == longest } ?? self
    }

    public func adopting(_ input: String) -> String {
        let typed = following(input)
        guard typed.code != code, let digits = Self.international(input) else { return input }
        return String(digits.dropFirst(typed.code.count))
    }

    private static func digits(_ input: String) -> String {
        input.filter { $0.isASCII && $0.isNumber }
    }

    private static func international(_ input: String) -> String? {
        let typed = digits(input)
        if input.trimmingCharacters(in: .whitespacesAndNewlines).hasPrefix("+") { return typed }
        return typed.hasPrefix("00") ? String(typed.dropFirst(2)) : nil
    }

    private func withoutTrunkPrefix(_ digits: String) -> String {
        switch code {
        case "39", "225", "229", "242": digits
        case "36" where digits.hasPrefix("06"): String(digits.dropFirst(2))
        case "7" where digits.count == 11 && digits.hasPrefix("8"): String(digits.dropFirst())
        default: digits.hasPrefix("0") ? String(digits.dropFirst()) : digits
        }
    }

    private static let table = """
        US1 CA1 RU7 KZ7 EG20 ZA27 GR30 NL31 BE32 FR33 ES34 HU36 IT39 RO40 CH41 AT43 GB44 DK45 SE46 NO47 PL48 DE49
        PE51 MX52 CU53 AR54 BR55 CL56 CO57 VE58 MY60 AU61 ID62 PH63 NZ64 SG65 TH66 JP81 KR82 VN84 CN86 TR90 IN91
        PK92 AF93 LK94 MM95 IR98 SS211 MA212 DZ213 TN216 LY218 GM220 SN221 MR222 ML223 GN224 CI225 BF226 NE227
        TG228 BJ229 MU230 LR231 SL232 GH233 NG234 TD235 CF236 CM237 CV238 ST239 GQ240 GA241 CG242 CD243 AO244
        GW245 SC248 SD249 RW250 ET251 SO252 DJ253 KE254 TZ255 UG256 BI257 MZ258 ZM260 MG261 RE262 ZW263 NA264
        MW265 LS266 BW267 SZ268 KM269 ER291 AW297 FO298 GL299 GI350 PT351 LU352 IE353 IS354 AL355 MT356 CY357
        FI358 BG359 LT370 LV371 EE372 MD373 AM374 BY375 AD376 MC377 SM378 UA380 RS381 ME382 XK383 HR385 SI386
        BA387 MK389 CZ420 SK421 LI423 BZ501 GT502 SV503 HN504 NI505 CR506 PA507 HT509 GP590 BO591 GY592 EC593
        GF594 PY595 MQ596 SR597 UY598 CW599 TL670 BN673 PG675 TO676 SB677 VU678 FJ679 PW680 WS685 KI686 NC687
        TV688 PF689 FM691 MH692 HK852 MO853 KH855 LA856 BD880 TW886 MV960 LB961 JO962 SY963 IQ964 KW965 SA966
        YE967 OM968 PS970 AE971 IL972 BH973 QA974 BT975 MN976 NP977 TJ992 TM993 AZ994 GE995 KG996 UZ998
        """
}
