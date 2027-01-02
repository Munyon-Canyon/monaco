import MonacoAPI
import SwiftUI
import Testing
import UIKit

@testable import Monaco

@MainActor
struct HomeSidesTests {
    @Test(.timeLimit(.minutes(1)), arguments: HomeSide.allCases)
    func thePageMatchesTheChosenSideFromTheFirstFrameAndAfterASwitch(first: HomeSide) async throws {
        let scene = try #require(
            UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first,
            "the test host has no window scene")
        let environment = AppEnvironment(
            auth: PrivyAuthService.processInstance ?? PrivyAuthService(),
            api: APIClient(
                serverURL: testServerURL, tokens: StubTokenProvider(token: "token-1"),
                transport: StubTransport(routes: [:])),
            hints: FakeHintSource(), isAuthenticated: { true }, endAuthSession: {})
        environment.navigator.homeSide = first
        let window = UIWindow(windowScene: scene)
        window.rootViewController = UIHostingController(
            rootView: NavigationStack { HomeTab.root() }
                .environment(environment)
                .environment(environment.sessionStore)
                .environment(ToastCenter()))
        window.makeKeyAndVisible()
        defer { TestWindow.close(window) }

        await ProposalTestWindow.until { Self.shownSide(in: window) == first }
        #expect(Self.shownSide(in: window) == first)

        let other: HomeSide = first == .feed ? .portfolio : .feed
        environment.navigator.homeSide = other
        await ProposalTestWindow.until { Self.shownSide(in: window) == other }
        #expect(Self.shownSide(in: window) == other)
    }

    private static func shownSide(in window: UIWindow) -> HomeSide? {
        window.layoutIfNeeded()
        let pages = scrollViews(in: window).first { $0.contentSize.width > $0.bounds.width * 1.5 }
        return pages.map { $0.contentOffset.x > $0.bounds.width / 2 ? .feed : .portfolio }
    }

    private static func scrollViews(in view: UIView) -> [UIScrollView] {
        view.subviews.flatMap { child in
            ((child as? UIScrollView).map { [$0] } ?? []) + scrollViews(in: child)
        }
    }
}
