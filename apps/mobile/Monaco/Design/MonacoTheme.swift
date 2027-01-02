import SwiftUI
import UIKit

/// Shared visual tokens. The values come from `designs/tokens.json`, which also writes the HTML prototypes' CSS:
/// edit that file and run `scripts/design/tokens.py`. Feature code uses the role names. The rule
/// that shapes the palette: **bright green text or line means money went up; the forest fill is
/// the one action on the screen; everything that only navigates is white.**
/// `MonacoContrastTests` pins all three, and every text pair's AA contrast.
enum MonacoTheme {
    static let background = Color(hex: 0x090704)
    static let surface = Color(hex: 0x1A1611)
    static let sheetSurface = Color(hex: 0x1A1611)
    static let surfaceSunken = Color(hex: 0x26211A)
    static let chatBubbleMine = Color(hex: 0x453D31)
    static let primaryText = Color(hex: 0xFFF9EC)
    static let secondaryText = Color(hex: 0xB9AF9D)
    static let controlText = Color(hex: 0xEFE7D8)
    static let tertiaryText = Color(hex: 0x7A7263)
    static let disabledLabel = Color(hex: 0x7A7263)
    static let border = Color(hex: 0x3A3328)
    static let outline = Color(hex: 0x5A5040)
    static let brandFill = Color(hex: 0x2B7A3E)
    static let onBrand = Color(hex: 0xFFF9EC)
    static let profit = Color(hex: 0x30F57A)
    static let profitOutline = Color(hex: 0x1F9A4E)
    static let loss = Color(hex: 0xFF6259)
    static let lossOutline = Color(hex: 0xA83C32)
    static let voteYes = Color(hex: 0x3E9B55)
    static let voteNeededFill = Color(hex: 0xD70015)
    static let voteNeededLabel = Color(hex: 0xFFFFFF)

    static let canvas = background

    static let cashFill = border

    static let ink = primaryText

    static let bodyText = primaryText

    static let muted = secondaryText

    static let hairline = border

    // MARK: Brand

    static let tint = primaryText

    static let link = tint

    static let action = brandFill

    static let onAction = onBrand

    static let gain = profit

    static let switchOn = brandFill

    static let brand = tint

    static let brandSoft = surfaceSunken

    static let brandWash = brandSoft

    static let brandOnWash = tint

    static let warningWash = Color(hex: 0x2C2819)

    // MARK: Glass and sheets

    static let sheetDim = Color(hex: 0x000000, alpha: 0.4)

    static let scrim = Color(hex: 0x000000, alpha: 0.6)

    // MARK: Retired hero band

    static let onHero = primaryText

    static let onHeroMuted = secondaryText

    static let onHeroHairline = hairline

    // MARK: Money

    static let profitVivid = Color(hex: 0x30F57A)
    static let onVivid = Color(hex: 0x0E1512)

    static let lossVivid = Color(hex: 0xFF453A)

    static let profitPill = profit.opacity(0.13)
    static let lossPill = loss.opacity(0.15)

    static let profitWash = Color.clear

    static let lossWash = Color.clear

    static let profitOnWash = profit

    static let lossOnWash = loss

    static let profitWashOnHero = Color.clear

    static let lossWashOnHero = Color.clear

    static let profitOnHero = profit

    static let lossOnHero = loss

    static let buyWash = surface

    static let sellWash = surface

    // MARK: Toast

    static let toastFill = surface

    static let toastStroke = hairline

    static let toastLabel = primaryText

    static let toastSuccessGlyph = primaryText

    static let toastErrorGlyph = loss

    // MARK: Identity card

    static let identityFill = surface

    static let onIdentity = primaryText

    static let onIdentityMuted = secondaryText

    static let onIdentityBody = primaryText

    static let pencilFill = surfaceSunken

    // MARK: Covers

    static let onCover = Color(hex: 0xFFFFFF)

    static let onCoverMuted = Color(hex: 0xC5D1CB)

    static let onCoverGlass = Color(hex: 0xFFFFFF, alpha: 0.09)

    static let onCoverGlassStroke = Color(hex: 0xFFFFFF, alpha: 0.14)

    static let coverStroke = Color(hex: 0xFFFFFF, alpha: 0.07)

    static let coverOverlay = Color(hex: 0x00130B, alpha: 0.80)

    static let coverOverlayReduced = Color(hex: 0x00130B, alpha: 0.91)

    static let discussionTint = tint

    static let pollVoteWash = brandFill

    static let unreadDot = voteNeededFill

    static let thesisBar = gain

    static let allocationTints: [Color] = [
        gain,
        Color(hex: 0x0A84FF),
        Color(hex: 0xBF5AF2),
        border,
    ]

    struct ShadowLayer {
        let color: Color
        let radius: CGFloat
        let y: CGFloat
    }

    enum Shadow {
        static let floating = ShadowLayer(
            color: Color(hex: 0x000000, alpha: 0.20),
            radius: 24,
            y: 8)

        static let sheet = ShadowLayer(
            color: Color(hex: 0x000000, alpha: 0.50),
            radius: 72,
            y: 22)
    }

    // MARK: Roles

    static let primaryButtonFill = brandFill

    static let primaryButtonLabel = onBrand

    static let secondaryButtonLabel = primaryText

    static let destructive = loss

    static let onDestructive = Color(hex: 0x000000)

    static let accent = tint

    static let disabled = Color(hex: 0x37453D)

    static let success = profit

    static let warning = Color(hex: 0xE6C477)

    // MARK: Gold

    static let crown = Color(hex: 0xFFD60A)

    static let gold = crown

    static let goldGlyph = crown

    /// Green for gains, red for losses, muted for zero / missing.
    /// Accepts ASCII "-" and the typographic minus "−" (U+2212) as a loss sign.
    static func signed(_ raw: String?) -> Color {
        let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if trimmed.isEmpty || trimmed == "—" {
            return muted
        }
        let isNegative = trimmed.hasPrefix("-") || trimmed.hasPrefix("\u{2212}")
        let magnitude = trimmed.drop(while: { !$0.isNumber && $0 != "." })
        let digitsOnly = magnitude.filter { $0.isNumber || $0 == "." }
        if digitsOnly.isEmpty || digitsOnly.allSatisfy({ $0 == "0" || $0 == "." }) {
            return muted
        }
        if isNegative { return loss }
        if trimmed.hasPrefix("+") { return profit }
        let numeric =
            trimmed
            .replacingOccurrences(of: "%", with: "")
            .replacingOccurrences(of: ",", with: "")
            .replacingOccurrences(of: "$", with: "")
        if let value = Double(numeric) {
            if value > 0 { return profit }
            if value < 0 { return loss }
        }
        return muted
    }

    nonisolated enum CabalTint: CaseIterable {
        case indigo, orange, teal, pink, purple, brown, blue, cyan

        static func forGroupId(_ groupId: String) -> CabalTint {
            let all = CabalTint.allCases
            let key = groupId.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            return all[Int(fnv1a64(key) % UInt64(all.count))]
        }

        static func fnv1a64(_ string: String) -> UInt64 {
            var hash: UInt64 = 0xCBF2_9CE4_8422_2325
            for byte in string.utf8 {
                hash ^= UInt64(byte)
                hash = hash &* 0x0000_0100_0000_01B3
            }
            return hash
        }
    }

    /// Every role is Inter scaled with a system text style, so it follows Dynamic Type. Figures add `.monospacedDigit()`.
    enum Typo {
        static let title = Font.monaco(28, relativeTo: .title).weight(.bold)
        static let moment = Font.monaco(60, relativeTo: .largeTitle).weight(.bold)
        static let ask = Font.monaco(40, relativeTo: .largeTitle).weight(.bold)
        static let count = Font.monaco(40, relativeTo: .largeTitle).weight(.semibold)
        static let nameplate = Font.monaco(40, relativeTo: .largeTitle).weight(.bold)
        static let lead = Font.monaco(24, relativeTo: .title2).weight(.medium)
        static let writing = Font.monaco(20, relativeTo: .title3)
        static let section = Font.monaco(20, relativeTo: .title3).weight(.semibold)
        static let input = Font.monaco(20, relativeTo: .title3)
        static let code = Font.monaco(28, relativeTo: .title).weight(.semibold)
        static let headline = Font.monaco(17, relativeTo: .body).weight(.semibold)
        static let menu = Font.monaco(17, relativeTo: .body).weight(.medium)
        static let body = Font.monaco(15, relativeTo: .subheadline)
        static let subhead = Font.monaco(13, relativeTo: .footnote)
        static let caption = Font.monaco(13, relativeTo: .footnote).weight(.medium)
        static let tab = Font.monaco(11, relativeTo: .caption2).weight(.medium)
        static let display = title
        /// The name on a pushed screen (cabal, stock, proposal).
        static let title2 = Font.monaco(22, relativeTo: .title2).weight(.bold)
        static let button = headline
        /// Text links, small buttons, chip and segment labels, toast text, a reaction chip's count.
        static let subheadStrong = Font.monaco(15, relativeTo: .subheadline).weight(.semibold)
        /// The "You" tag, a count, a status label.
        static let captionStrong = Font.monaco(13, relativeTo: .footnote).weight(.semibold)
        static let rank = Font.monaco(15, relativeTo: .subheadline).weight(.semibold).monospacedDigit()

        // MARK: Retired roles, aliased until their call sites move

        static var rowTitle: Font { headline }
        static var bodyStrong: Font { headline }
        static let callout = subhead
        static let calloutStrong = subheadStrong
        static let micro = captionStrong
        /// The SF Mono market voice is gone: a ticker sets in Inter.
        static var ticker: Font { headline }
        static let quote = Font.monaco(15, relativeTo: .subheadline).weight(.semibold).monospacedDigit()
        static let data = Font.monaco(15, relativeTo: .subheadline).monospacedDigit()
        static let dataStrong = Font.monaco(15, relativeTo: .subheadline).weight(.semibold).monospacedDigit()
        static let dataCaption = Font.monaco(15, relativeTo: .subheadline).weight(.medium).monospacedDigit()
        static let dataMicro = Font.monaco(13, relativeTo: .footnote).weight(.semibold).monospacedDigit()
        static let stamp = Font.monaco(13, relativeTo: .footnote).weight(.medium).monospacedDigit()
    }

    enum Radius {
        static let card: CGFloat = 26
        static let box: CGFloat = 18
        static let inner: CGFloat = 14
        static let sheet: CGFloat = 49
        static let popup: CGFloat = 38
        static let cardTight: CGFloat = 26
        static let identity: CGFloat = 26
        static let compact: CGFloat = 26
        static let small: CGFloat = 14
        static let field: CGFloat = 14
        static let search: CGFloat = 14
        static let notice: CGFloat = 14
        static let art: CGFloat = 14
        static let button: CGFloat = 14
        static let chip: CGFloat = 14
        static let tile: CGFloat = 14
        static let badge: CGFloat = 8
        static let pill: CGFloat = 6
        static let bubble: CGFloat = 17
        static let toast: CGFloat = 15
        static let shareCard: CGFloat = 32
        static let squircleFraction: CGFloat = 0.318
    }

    enum Space {
        static let xs: CGFloat = 4
        static let s: CGFloat = 8
        static let sm: CGFloat = 12
        static let m: CGFloat = 16
        static let l: CGFloat = 24
        static let xl: CGFloat = 32
        static let gutter: CGFloat = 16
        static let section: CGFloat = 16
        static let root: CGFloat = 24
        static let cardPadding: CGFloat = 12
        static let titleGap: CGFloat = 6
        static let stackGap: CGFloat = 8
        static let tabClear: CGFloat = 104
        static let homeClear: CGFloat = 40
    }

    enum ReactionChipMetrics {
        static let visibleHeight: CGFloat = 24
        static let compactVisibleHeight: CGFloat = 22
        static let minWidth: CGFloat = 44
        static let horizontalPadding: CGFloat = 8
        static let gap: CGFloat = 4
        static let tapSize: CGFloat = 44
    }
}

extension MonacoTheme.Radius {
    static func inner(of outer: CGFloat, padding: CGFloat) -> CGFloat {
        max(outer - padding, 0)
    }
}

extension MonacoTheme.CabalTint {
    var fill: Color {
        switch self {
        case .indigo: return Color(hex: 0x5E5CE6)
        case .orange: return Color(hex: 0xFF9F0A)
        case .teal: return Color(hex: 0x40C8E0)
        case .pink: return Color(hex: 0xFF375F)
        case .purple: return Color(hex: 0xBF5AF2)
        case .brown: return Color(hex: 0xAC8E68)
        case .blue: return Color(hex: 0x0A84FF)
        case .cyan: return Color(hex: 0x64D2FF)
        }
    }

    var onFill: Color { self == .indigo ? .white : .black }

    var soft: Color { fill.opacity(0.12) }

    var onInk: Color { stroke }

    var stroke: Color { fill }

    /// Background fill for a cabal: `CabalTint.forGroupId(groupId).fill`.
    static func fill(forGroupId groupId: String) -> Color {
        forGroupId(groupId).fill
    }

    /// Low-alpha wash for a cabal: `CabalTint.forGroupId(groupId).soft`.
    static func soft(forGroupId groupId: String) -> Color {
        forGroupId(groupId).soft
    }

    /// Chart line colour for a cabal: `CabalTint.forGroupId(groupId).stroke`.
    static func stroke(forGroupId groupId: String) -> Color {
        forGroupId(groupId).stroke
    }
}

/// Retired with Avenir Next: nothing in the app sets it any more. The PostScript names, so a
/// weight asked for in SwiftUI terms lands on a real face.
enum MonacoTypeface {
    static func avenirNext(_ weight: Font.Weight) -> String {
        switch weight {
        case .ultraLight, .thin, .light: return "AvenirNext-Regular"
        case .regular: return "AvenirNext-Regular"
        case .medium: return "AvenirNext-Medium"
        case .semibold: return "AvenirNext-DemiBold"
        case .bold, .heavy, .black: return "AvenirNext-Bold"
        default: return "AvenirNext-DemiBold"
        }
    }
}

extension Color {
    /// A fixed colour from an 0xRRGGBB literal.
    init(hex: UInt32, alpha: Double = 1) {
        self.init(uiColor: UIColor(hex: hex, alpha: alpha))
    }
}

extension UIColor {
    nonisolated convenience init(hex: UInt32, alpha: Double = 1) {
        self.init(
            red: CGFloat((hex >> 16) & 0xFF) / 255,
            green: CGFloat((hex >> 8) & 0xFF) / 255,
            blue: CGFloat(hex & 0xFF) / 255,
            alpha: CGFloat(alpha)
        )
    }
}
