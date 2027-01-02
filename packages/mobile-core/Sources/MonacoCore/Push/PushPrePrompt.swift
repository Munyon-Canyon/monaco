import Foundation
import Observation

@Observable
@MainActor
public final class PushPrePrompt {
    private static let shownKey = "pushPrePromptShown"

    public var isPresented = false
    public private(set) var sample: PushSample?

    private let authorization: any NotificationAuthorizing
    private let defaults: UserDefaults
    private let register: @MainActor () -> Void

    public init(
        authorization: any NotificationAuthorizing,
        defaults: UserDefaults,
        register: @escaping @MainActor () -> Void
    ) {
        self.authorization = authorization
        self.defaults = defaults
        self.register = register
    }

    public func noteCabalJoined() async {}

    public func isUnasked() async -> Bool {
        PushPrePromptPolicy.shouldShow(
            status: await authorization.status(), alreadyShown: defaults.bool(forKey: Self.shownKey))
    }

    public func noteFirstVote(sample: PushSample) async {
        guard await isUnasked() else { return }
        self.sample = sample
        isPresented = true
    }

    public func turnOn() async {
        markShown()
        let granted = await authorization.request()
        isPresented = false
        if granted { register() }
    }

    public func deliverQuietly() async {
        markShown()
        let granted = await authorization.requestProvisional()
        isPresented = false
        if granted { register() }
    }

    public func notNow() {
        markShown()
        isPresented = false
    }

    private func markShown() {
        defaults.set(true, forKey: Self.shownKey)
    }
}
