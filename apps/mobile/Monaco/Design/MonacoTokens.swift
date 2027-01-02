import SwiftUI

extension MonacoTheme {
    static let fontFamily = "Inter Variable"

    enum Size {
        static let button: CGFloat = 50
        static let buttonSmall: CGFloat = 44
        static let buttonEdge: CGFloat = 3
        static let buttonSink: CGFloat = 2
        static let row: CGFloat = 68
        static let segment: CGFloat = 44
        static let tabBar: CGFloat = 62
        static let tabBarMargin: CGFloat = 21
        static let chart: CGFloat = 176
        static let hero: CGFloat = 280
        static let banner: CGFloat = 170
        static let bannerTall: CGFloat = 300
        static let tab: CGFloat = 46
        static let crest: CGFloat = 72
        static let label: CGFloat = 28
        static let key: CGFloat = 54
        static let slide: CGFloat = 64
        static let slideDome: CGFloat = 52
    }

    enum Motion {
        static let sink: Double = 0.08
        static let press: Double = 0.16
        static let change: Double = 0.25
        static let move: Double = 0.4
    }

    static let orb: [Color] = [
        Color(hex: 0xFFA726), Color(hex: 0x0E5A38), Color(hex: 0x090704), Color(hex: 0xFF9560),
    ]
}

extension MonacoTheme.Shadow {
    static let glass = MonacoTheme.ShadowLayer(color: Color(hex: 0x000000, alpha: 0.34), radius: 9, y: 6)
    static let solid = MonacoTheme.ShadowLayer(color: Color(hex: 0x000000, alpha: 0.35), radius: 10, y: 8)
    static let lens = MonacoTheme.ShadowLayer(color: Color(hex: 0x000000, alpha: 0.35), radius: 5, y: 3)
    static let count = MonacoTheme.ShadowLayer(color: Color(hex: 0x000000, alpha: 0.45), radius: 2.5, y: 2)
    static let well = MonacoTheme.ShadowLayer(color: Color(hex: 0x000000, alpha: 0.8), radius: 2.5, y: 2)
    static let button = MonacoTheme.ShadowLayer(color: Color(hex: 0x000000, alpha: 0.42), radius: 8, y: 9)
    static let buttonPressed = MonacoTheme.ShadowLayer(color: Color(hex: 0x000000, alpha: 0.42), radius: 4, y: 4)
}

extension MonacoMaterial {
    static let glass = MonacoMaterial(
        fill: [
            .init(color: Color(hex: 0xFFF9EC, alpha: 0.15), location: 0),
            .init(color: Color(hex: 0xFFF9EC, alpha: 0.03), location: 0.55),
            .init(color: Color(hex: 0xFFF9EC, alpha: 0.07), location: 1),
        ],
        base: Color(hex: 0x1E1A14, alpha: 0.66),
        light: Color(hex: 0xFFF9EC, alpha: 0.42),
        floor: Color(hex: 0xFFF9EC, alpha: 0.1),
        rim: Color(hex: 0xFFF9EC, alpha: 0.16),
        edge: Color(hex: 0x1A160F),
        shadow: MonacoTheme.Shadow.glass)
    static let glassOff = MonacoMaterial(
        fill: [
            .init(color: Color(hex: 0xFFF9EC, alpha: 0.15), location: 0),
            .init(color: Color(hex: 0xFFF9EC, alpha: 0.03), location: 0.55),
            .init(color: Color(hex: 0xFFF9EC, alpha: 0.07), location: 1),
        ],
        base: Color(hex: 0x1E1A14, alpha: 0.66),
        light: Color(hex: 0xFFF9EC, alpha: 0.2),
        floor: Color(hex: 0xFFF9EC, alpha: 0.05),
        rim: Color(hex: 0xFFF9EC, alpha: 0.1),
        edge: Color(hex: 0x1A160F))
    static let quiet = MonacoMaterial(
        fill: [
            .init(color: Color(hex: 0xFFF9EC, alpha: 0.1), location: 0),
            .init(color: Color(hex: 0xFFF9EC, alpha: 0), location: 0.55),
        ],
        base: Color(hex: 0x14100C, alpha: 0.9),
        light: Color(hex: 0xFFF9EC, alpha: 0.42),
        floor: Color(hex: 0xFFF9EC, alpha: 0.1),
        rim: Color(hex: 0xFFF9EC, alpha: 0.16),
        edge: Color(hex: 0x1A160F))
    static let go = MonacoMaterial(
        fill: [
            .init(color: Color(hex: 0x2F8244), location: 0),
            .init(color: Color(hex: 0x1B6334), location: 0.5),
            .init(color: Color(hex: 0x11512A), location: 1),
        ],
        light: Color(hex: 0xD6FFE2, alpha: 0.5),
        floor: Color(hex: 0xFFF9EC, alpha: 0.1),
        rim: Color(hex: 0xFFF9EC, alpha: 0.12),
        edge: Color(hex: 0x0B3318))
    static let goTrack = MonacoMaterial(
        fill: [
            .init(color: Color(hex: 0x14371F), location: 0),
            .init(color: Color(hex: 0x14371F), location: 1),
        ],
        light: Color(hex: 0x000000, alpha: 0.5),
        rim: Color(hex: 0x2B7A3E))
    static let goOff = MonacoMaterial(
        fill: [
            .init(color: Color(hex: 0x2F8244, alpha: 0.42), location: 0),
            .init(color: Color(hex: 0x11512A, alpha: 0.3), location: 1),
        ],
        base: Color(hex: 0x10140E, alpha: 0.72),
        light: Color(hex: 0xFFF9EC, alpha: 0.14),
        floor: Color(hex: 0xFFF9EC, alpha: 0.05),
        rim: Color(hex: 0xFFF9EC, alpha: 0.1),
        edge: Color(hex: 0x0C1B11))
    static let stop = MonacoMaterial(
        fill: [
            .init(color: Color(hex: 0xA83C32), location: 0),
            .init(color: Color(hex: 0x872B23), location: 0.5),
            .init(color: Color(hex: 0x6B1F19), location: 1),
        ],
        light: Color(hex: 0xFFBEAA, alpha: 0.75),
        floor: Color(hex: 0xFFF9EC, alpha: 0.1),
        rim: Color(hex: 0xFFF9EC, alpha: 0.12),
        edge: Color(hex: 0x45130D))
    static let lens = MonacoMaterial(
        fill: [
            .init(color: Color(hex: 0xFFF9EC, alpha: 0.34), location: 0),
            .init(color: Color(hex: 0xFFF9EC, alpha: 0.12), location: 0.6),
            .init(color: Color(hex: 0xFFF9EC, alpha: 0.2), location: 1),
        ],
        light: Color(hex: 0xFFF9EC, alpha: 0.7),
        rim: Color(hex: 0xFFF9EC, alpha: 0.3),
        shadow: MonacoTheme.Shadow.lens)
    static let chip = MonacoMaterial(
        fill: [],
        base: Color(hex: 0x1E1A14, alpha: 0.66),
        light: Color(hex: 0xFFF9EC, alpha: 0.24),
        rim: Color(hex: 0xFFF9EC, alpha: 0.14))
    static let solid = MonacoMaterial(
        fill: [
            .init(color: Color(hex: 0x25201A), location: 0),
            .init(color: Color(hex: 0x1A1611), location: 1),
        ],
        light: Color(hex: 0xFFF9EC, alpha: 0.24),
        rim: Color(hex: 0xFFF9EC, alpha: 0.05),
        shadow: MonacoTheme.Shadow.solid,
        height: 96)
    static let raised = MonacoMaterial(
        fill: [
            .init(color: Color(hex: 0x302A21), location: 0),
            .init(color: Color(hex: 0x231E17), location: 1),
        ],
        light: Color(hex: 0xFFF9EC, alpha: 0.26),
        floor: Color(hex: 0x000000, alpha: 0.35))
    static let carved = MonacoMaterial(
        fill: [],
        base: Color(hex: 0x1B1711),
        floor: Color(hex: 0xFFF9EC, alpha: 0.13))
    static let icon = MonacoMaterial(
        fill: [
            .init(color: Color(hex: 0x6A6051), location: 0),
            .init(color: Color(hex: 0x2F291F), location: 1),
        ],
        light: Color(hex: 0xFFF9EC, alpha: 0.55),
        floor: Color(hex: 0x000000, alpha: 0.3),
        shadow: MonacoTheme.Shadow.count)
    static let picture = MonacoMaterial(
        fill: [
            .init(color: Color(hex: 0x4A4235), location: 0),
            .init(color: Color(hex: 0x2A251D), location: 0.55),
            .init(color: Color(hex: 0x1D1914), location: 1),
        ],
        light: Color(hex: 0xFFF9EC, alpha: 0.45),
        floor: Color(hex: 0x000000, alpha: 0.4),
        rim: Color(hex: 0xFFF9EC, alpha: 0.16))
    static let count = MonacoMaterial(
        fill: [
            .init(color: Color(hex: 0xDC1F32), location: 0),
            .init(color: Color(hex: 0xA80011), location: 1),
        ],
        light: Color(hex: 0xFFC8C8, alpha: 0.7),
        floor: Color(hex: 0x000000, alpha: 0.25),
        shadow: MonacoTheme.Shadow.count)
}
