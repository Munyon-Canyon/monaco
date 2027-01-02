import MonacoAPI
import Observation

public struct FeedPerson: Identifiable, Equatable, Sendable {
    public let id: String
    public let handle: String
    public let name: String
    public let photoURL: String?
    public let note: String
    public var followedByMe = false
}

@Observable
@MainActor
public final class FeedPeopleModel {
    public static let limit = 4

    public private(set) var people: [FeedPerson]?
    public private(set) var didFail = false
    public private(set) var lastError: APIError?
    public private(set) var failureTick = 0

    private let api: APIClient
    private var toggling: Set<String> = []

    public init(api: APIClient) {
        self.api = api
    }

    public func isToggling(_ id: String) -> Bool { toggling.contains(id) }

    public func load() async {
        guard people == nil else { return }
        await refresh()
    }

    public func refresh() async {
        let api = api
        async let top = try? Self.board(.all, api: api)
        async let followed = try? Self.board(.friends, api: api)
        async let matches = try? api.read { client in
            try await client.getMeContactsMatches(query: .init(limit: 50)).ok.body.json.items
        }
        let (ranked, known, contacts) = await (top, followed, matches)
        guard !Task.isCancelled else { return }
        let picked = Self.pick(
            ranked: known == nil ? [] : ranked ?? [], followed: known ?? [], contacts: contacts ?? [])
        didFail = picked.isEmpty && (ranked == nil || known == nil || contacts == nil)
        if !didFail { people = picked }
    }

    public func toggle(_ id: String) async {
        guard let person = people?.first(where: { $0.id == id }), !toggling.contains(id) else { return }
        toggling.insert(id)
        defer { toggling.remove(id) }
        set(id, following: !person.followedByMe)
        do {
            set(id, following: try await send(id, following: !person.followedByMe))
        } catch {
            set(id, following: person.followedByMe)
            lastError = APIError(error)
            failureTick += 1
        }
    }

    static func pick(
        ranked: [Components.Schemas.LeaderboardRow], followed: [Components.Schemas.LeaderboardRow],
        contacts: [Components.Schemas.ContactMatch]
    ) -> [FeedPerson] {
        var taken = Set(followed.map(\.subject.id)).union(contacts.filter(\.followedByMe).map(\.userId))
        let friends = contacts.filter { taken.insert($0.userId).inserted }.map {
            FeedPerson(
                id: $0.userId, handle: $0.handle, name: $0.displayName.isEmpty ? $0.handle : $0.displayName,
                photoURL: $0.photoUrl, note: "In your contacts")
        }
        let leaders = ranked.compactMap { row -> FeedPerson? in
            guard let bps = row.returnBps, bps > 0, let handle = row.subject.handle,
                taken.insert(row.subject.id).inserted
            else { return nil }
            let percent = PercentFormatter.format(basisPoints: bps, signed: false, fractionDigits: 1)
            return FeedPerson(
                id: row.subject.id, handle: handle, name: row.subject.name, photoURL: row.subject.pictureUrl,
                note: "Up \(percent) this month")
        }
        let shownLeaders = leaders.prefix(max(limit - friends.count, limit - 1))
        return Array((shownLeaders + friends).prefix(limit))
    }

    private nonisolated static func board(
        _ filter: Components.Parameters.LeaderboardFilter, api: APIClient
    ) async throws -> [Components.Schemas.LeaderboardRow] {
        try await api.read { client in
            try await client.getPeopleLeaderboard(
                query: .init(range: ._1m, limit: 50, filter: filter)
            ).ok.body.json.rows
        }
    }

    private func send(_ id: String, following: Bool) async throws -> Bool {
        let submission = IdempotentSubmission()
        if following {
            return try await api.submit(submission, payload: id, operation: "postUserFollow") { client, key in
                try await client.postUserFollow(
                    path: .init(id: id), headers: .init(idempotencyKey: key), body: .json(.init(source: "suggested"))
                ).ok.body.json
            }.following
        }
        return try await api.submit(submission, payload: id, operation: "deleteUserFollow") { client, key in
            try await client.deleteUserFollow(path: .init(id: id), headers: .init(idempotencyKey: key)).ok.body.json
        }.following
    }

    private func set(_ id: String, following: Bool) {
        guard let index = people?.firstIndex(where: { $0.id == id }) else { return }
        people?[index].followedByMe = following
    }
}
