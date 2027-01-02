import MonacoAPI
import MonacoCore
import SwiftUI
import Testing
import UIKit

@testable import Monaco

@MainActor
struct PostActionRowTests {
    private typealias Reaction = Components.Schemas.Reaction

    private func row(_ reactions: [Reaction], replyIdentifier: String? = "reply") -> some View {
        PostActionRow(
            target: .comment("c1"), reactions: reactions, replyIdentifier: replyIdentifier, onToggle: { _ in },
            onReply: {}, share: { EmptyView() })
    }

    @Test func theHeartIsNeverRepeatedAsAChip() throws {
        let shown = try identifiers(
            in: row([
                Reaction(emoji: QuickReactions.like, count: 3, mine: true), Reaction(emoji: "🎉", count: 1, mine: false),
            ]))
        #expect(shown.contains("like-comment-c1"))
        #expect(shown.filter { $0.hasPrefix("reaction-chip-") } == ["reaction-chip-comment-c1-1F389"])
    }

    @Test func aReaderWhoCannotReplyIsNotOfferedIt() throws {
        #expect(try identifiers(in: row([])).contains("reply"))
        #expect(try !identifiers(in: row([], replyIdentifier: nil)).contains("reply"))
    }

    @Test func everyControlKeepsAFullTapTarget() {
        let size = UIHostingController(rootView: PostActionLabel(icon: .reply)).sizeThatFits(
            in: CGSize(width: 400, height: 400))
        #expect(size.width >= 44 && size.height >= 44)
    }

    private func identifiers(in view: some View) throws -> Set<String> {
        try AccessibilityTree.setAutomation(enabled: true)
        defer { try? AccessibilityTree.setAutomation(enabled: false) }
        let window = UIWindow(frame: CGRect(x: 0, y: 0, width: 390, height: 300))
        window.rootViewController = UIHostingController(rootView: view)
        window.makeKeyAndVisible()
        defer { TestWindow.close(window) }
        window.layoutIfNeeded()
        RunLoop.main.run(until: Date().addingTimeInterval(0.2))
        return Set(AccessibilityTree.identifiers(in: window))
    }
}
