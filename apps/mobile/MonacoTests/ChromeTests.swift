import SwiftUI
import Testing
import UIKit

@testable import Monaco

@MainActor
struct ChromeTests {
    @Test func tabsKeepTheirOrderAndIdentifiers() {
        #expect(MainTab.allCases == [.home, .cabals, .stocks, .profile])
        #expect(
            MainTab.allCases.map(\.accessibilityIdentifier)
                == ["tab-home", "tab-cabals", "tab-assets", "tab-profile"])
        #expect(MainTab.allCases.map(\.title) == ["Home", "Cabals", "Markets", "Profile"])
    }

    @Test func sheetsOpenAtLargeFromXxxLargeAndAtTheFirstDetentBelow() {
        let withLarge: [PresentationDetent] = [.height(240), .large]
        let halfOnly: [PresentationDetent] = [.medium]
        #expect(MonacoSheetDetents.preferred(in: withLarge, dynamicTypeSize: .xxxLarge) == .large)
        #expect(MonacoSheetDetents.preferred(in: withLarge, dynamicTypeSize: .accessibility3) == .large)
        #expect(MonacoSheetDetents.preferred(in: withLarge, dynamicTypeSize: .xxLarge) == .height(240))
        #expect(MonacoSheetDetents.preferred(in: halfOnly, dynamicTypeSize: .large) == .medium)
        #expect(MonacoSheetDetents.preferred(in: halfOnly, dynamicTypeSize: .xxxLarge) == .medium)
    }

    @Test func theGlassButtonHitAreaIsAtLeast44AtEveryStyleAndSize() {
        let styles: [MonacoGlassButton.Style] = [.glass, .quiet, .selected, .onCover]
        let sizes: [MonacoGlassButton.Size] = [.regular, .compact]
        let placements: [MonacoGlassButton.Placement] = [.content, .toolbar]
        for style in styles {
            for size in sizes {
                for placement in placements {
                    let button = MonacoGlassButton(
                        systemImage: "xmark", accessibilityLabel: "Close", style: style, placement: placement,
                        size: size
                    ) {}
                    let host = UIHostingController(rootView: button)
                    let fitted = host.sizeThatFits(in: CGSize(width: 300, height: 300))
                    #expect(fitted.width >= 44)
                    #expect(fitted.height >= 44)
                }
            }
        }
    }
}
