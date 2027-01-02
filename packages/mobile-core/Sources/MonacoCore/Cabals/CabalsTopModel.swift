import MonacoAPI
import Observation

public struct CabalsTopTile: Identifiable, Equatable, Sendable {
    public struct Crowd: Equatable, Sendable {
        public let memberCount: Int32
        public let faces: [CabalFace]
    }

    public let id: String
    public let name: String
    public let pictureURL: String?
    public let pnlText: String
    public let returnText: String
    public internal(set) var crowd: Crowd?

    init(_ row: Components.Schemas.LeaderboardRow) {
        id = row.subject.id
        name = row.subject.name
        pictureURL = row.subject.pictureUrl
        pnlText = CabalsTabCopy.shortDollars(signedMicros: row.pnlMicros)
        returnText = PortfolioSummary.percent(row.returnBps)
    }
}

@Observable
@MainActor
public final class CabalsTopModel {
    public enum Phase: Equatable, Sendable {
        case loading
        case hidden
        case ready([CabalsTopTile])
    }

    static let shown = 5

    public private(set) var phase = Phase.loading

    private let api: APIClient
    private let hints: any HintSource
    private var generation = 0
    private var crowds: [String: CabalsTopTile.Crowd] = [:]
    @ObservationIgnored private lazy var refresher = HintRefresher { [weak self] in await self?.load() }

    public init(api: APIClient, hints: any HintSource) {
        self.api = api
        self.hints = hints
    }

    public func load() async {
        generation += 1
        let issued = generation
        do {
            let board = try await api.read {
                try await $0.getCabalsLeaderboard(query: .init(range: ._1m, limit: Self.shown, sort: .pnl))
                    .ok.body.json
            }
            guard issued == generation, !Task.isCancelled else { return }
            show(board.rows.map(CabalsTopTile.init))
            await loadCrowds(of: board.rows.map(\.subject.id))
            guard issued == generation, !Task.isCancelled else { return }
            show(board.rows.map(CabalsTopTile.init))
        } catch {
            guard issued == generation, !Task.isCancelled else { return }
            if case .ready = phase { return }
            phase = .hidden
        }
    }

    public func observe() async {
        await refresher.observe(hints.hints(matching: .global(what: "leaderboards_updated")))
    }

    public func setVisible(_ visible: Bool) {
        refresher.setVisible(visible)
    }

    private func show(_ tiles: [CabalsTopTile]) {
        let filled = tiles.prefix(Self.shown).map { tile in
            var tile = tile
            tile.crowd = crowds[tile.id]
            return tile
        }
        phase = filled.isEmpty ? .hidden : .ready(filled)
    }

    private func loadCrowds(of ids: [String]) async {
        let api = api
        await withTaskGroup(of: (String, CabalsTopTile.Crowd?).self) { group in
            for id in ids.prefix(Self.shown) {
                group.addTask {
                    let cabal = try? await api.read { try await $0.getCabal(path: .init(id: id)).ok.body.json }
                    return (id, cabal.map(CabalsTopTile.Crowd.init))
                }
            }
            for await (id, crowd) in group {
                if let crowd { crowds[id] = crowd }
            }
        }
    }
}

extension CabalsTopTile.Crowd {
    init(_ cabal: Components.Schemas.Cabal) {
        memberCount = cabal.memberCount
        faces = cabal.members.prefix(CabalFace.shownOnCover).map {
            CabalFace(id: $0.userId, name: $0.displayName, photoURL: $0.photoUrl)
        }
    }
}
