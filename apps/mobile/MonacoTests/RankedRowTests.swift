import MonacoCore
import SwiftUI
import Testing
import UIKit

@testable import Monaco

@MainActor
struct RankedRowTests {
    private static func row(isYou: Bool = false) -> RankedRow<Color> {
        RankedRow(rank: 8, name: "Andres", isYou: isYou, pnl: "+$456", percent: "+4.1%", direction: .up) {
            Color.gray
        }
    }

    private static func fitted(_ view: some View, at size: DynamicTypeSize = .large) -> CGSize {
        UIHostingController(rootView: view.environment(\.dynamicTypeSize, size))
            .sizeThatFits(in: CGSize(width: 390, height: CGFloat.greatestFiniteMagnitude))
    }

    @Test func aRowReadsItsRankNameDollarsAndPercent() {
        let up = RankedRowSpeech.spoken(rank: 8, name: "Andres", isYou: true, pnl: "+$456", percent: "+4.1%")
        let down = RankedRowSpeech.spoken(
            rank: 2, name: "Rosa", isYou: false, pnl: "\u{2212}$47", percent: "\u{2212}1.7%")

        #expect(up == "8th. You. up 456 dollars, up 4.1 percent.")
        #expect(down == "2nd. Rosa. down 47 dollars, down 1.7 percent.")
    }

    @Test func theFiguresStackUnderTheNameAtAccessibility3() async throws {
        let inline = Self.fitted(Self.row()).height
        let stacked = Self.fitted(Self.row(), at: .accessibility3).height
        let labels = try await RenderedView.labels(Self.row(), size: .accessibility3) { !$0.isEmpty }

        #expect(stacked > inline + 40, "inline \(inline), stacked \(stacked)")
        #expect(labels.count == 1, "labels: \(labels)")
    }

    @Test(arguments: [DynamicTypeSize.large, .accessibility3])
    func theBandNeverChangesTheRowHeight(size: DynamicTypeSize) {
        let band = Self.fitted(Self.row(isYou: true), at: size).height
        let plain = Self.fitted(Self.row(), at: size).height
        #expect(band == plain, "band \(band), plain \(plain)")
    }
}
