import Foundation
import MonacoAPI
import Observation

public struct OwnProfileCard: Equatable, Sendable {
    public let displayName: String
    public let handle: String?
    public let bio: String?
    public let photoURL: URL?

    public init(displayName: String, handle: String?, bio: String?, photoURL: URL?) {
        self.displayName = displayName
        self.handle = handle
        self.bio = bio
        self.photoURL = photoURL
    }
}

public struct OwnProfileCounts: Equatable, Sendable {
    public let followers: Int
    public let following: Int

    public init(followers: Int, following: Int) {
        self.followers = followers
        self.following = following
    }
}

@Observable
@MainActor
public final class OwnProfileModel {
    public enum Phase: Equatable, Sendable {
        case idle
        case loading
        case loaded
        case failed
    }

    public private(set) var phase: Phase = .idle
    public private(set) var user: Components.Schemas.PublicProfile?

    private let api: APIClient
    private let hints: any HintSource
    private let viewerID: String
    private var generation = 0

    @ObservationIgnored private lazy var refresher = HintRefresher { [weak self] in await self?.load() }

    public init(api: APIClient, hints: any HintSource, viewerID: String) {
        self.api = api
        self.hints = hints
        self.viewerID = viewerID
    }

    public var userID: String { viewerID }

    public var card: OwnProfileCard? {
        guard let user else { return nil }
        let name = user.displayName.trimmingCharacters(in: .whitespacesAndNewlines)
        let bio = user.bio?.trimmingCharacters(in: .whitespacesAndNewlines)
        return OwnProfileCard(
            displayName: name.isEmpty ? "Member" : name, handle: user.handle,
            bio: bio?.isEmpty == false ? bio : nil, photoURL: user.photoUrl.flatMap(URL.init(string:)))
    }

    public var counts: OwnProfileCounts? {
        guard let user else { return nil }
        return OwnProfileCounts(followers: user.followerCount, following: user.followingCount)
    }

    public func load() async {
        generation += 1
        let issued = generation
        if user == nil { phase = .loading }
        do {
            let id = viewerID
            let next = try await api.read { try await $0.getUser(path: .init(id: id)).ok.body.json }
            guard issued == generation else { return }
            user = next
            phase = .loaded
        } catch {
            guard issued == generation, !Task.isCancelled else { return }
            if user == nil { phase = .failed }
        }
    }

    public func observe() async {
        await refresher.observe(hints.hints(matching: .user(what: "balance_changed")))
    }

    public func setVisible(_ visible: Bool) {
        refresher.setVisible(visible)
    }
}
