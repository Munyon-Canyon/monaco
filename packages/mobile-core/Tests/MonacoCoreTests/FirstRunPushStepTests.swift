import XCTest

@testable import MonacoCore

final class FirstRunPushStepTests: XCTestCase {
    private func me(
        phoneLinked: Bool = false, authState: SessionProfile.AuthState = .onboardingCompleted,
        accountStatus: SessionProfile.AccountStatus = .active
    ) -> SessionProfile {
        SessionProfile(
            userID: "user-1", handle: "ana", displayName: "Ana", photoURL: nil, authState: authState,
            accountStatus: accountStatus, loginProvider: .sms, memberWalletAddress: "wallet-1",
            phoneLinked: phoneLinked, xUsername: nil, handleChangeableAt: nil, createdAt: Date())
    }

    func testTheNotificationsStepIsTheLastOneAndOnlyWhilePending() {
        XCTAssertEqual(
            FirstRunGate.destination(for: me(), onboardingCursor: .finished, pushStepPending: true), .notifications)
        XCTAssertEqual(
            FirstRunGate.destination(for: me(), onboardingCursor: .finished, pushStepPending: false),
            .app(restricted: false))
        XCTAssertEqual(
            FirstRunGate.destination(
                for: me(phoneLinked: true), onboardingCursor: .finished, contactsPromptSeen: false,
                pushStepPending: true), .findFriends)
        XCTAssertEqual(
            FirstRunGate.destination(for: me(authState: .created), onboardingCursor: .start, pushStepPending: true),
            .phone)
    }

    func testASuspendedMemberIsNotAskedForNotifications() {
        XCTAssertEqual(
            FirstRunGate.destination(
                for: me(accountStatus: .suspended), onboardingCursor: .finished, pushStepPending: true),
            .app(restricted: true))
    }

    func testThePendingStepIsRememberedForThatUserUntilItIsAnswered() throws {
        let suite = "push-step-\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }
        XCTAssertFalse(FirstRunGate.pushStepPending(userID: "a", in: defaults))
        FirstRunGate.setPushStepPending(true, userID: "a", in: defaults)
        XCTAssertTrue(FirstRunGate.pushStepPending(userID: "a", in: defaults))
        XCTAssertFalse(FirstRunGate.pushStepPending(userID: "b", in: defaults))
        FirstRunGate.setPushStepPending(false, userID: "a", in: defaults)
        XCTAssertFalse(FirstRunGate.pushStepPending(userID: "a", in: defaults))
    }
}
