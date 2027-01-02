#if DEBUG
import MonacoAPI
import MonacoCore
import MonacoFlows
import SwiftUI

enum LeaderboardSampleScenario: String, CaseIterable {
    case people
    case peopleDocked
    case cabals
    case friends
    case empty
    case friendsEmpty
    case loading
    case error

    static let launchArgument = "-MonacoLeaderboardSample"

    var board: LeaderboardBoardKind {
        switch self {
        case .cabals: .cabals
        case .friends, .friendsEmpty: .friends
        default: .people
        }
    }

    var script: SampleAPIScript {
        var script = SampleAPIScript()
        switch self {
        case .people: script.peopleBoard = Self.peopleRows
        case .peopleDocked:
            script.peopleBoard = Self.peopleRows.filter { $0.subject.id != Self.viewer.subject.id }
            script.boardViewer = Self.person(1_284, "andres", "Andres", pnl: -12_400_000, bps: -130)
        case .cabals: script.cabalBoard = Self.cabalRows
        case .friends: script.peopleBoard = Array(Self.peopleRows.prefix(5))
        case .empty, .friendsEmpty: script.mode = .empty
        case .loading: script.mode = .hang
        case .error: script.boardsFail = true
        }
        if self == .people || self == .friends { script.boardViewer = Self.viewer }
        return script
    }

    private static let viewer = person(8, "andres", "Andres", pnl: 456_000_000, bps: 410)

    private static let peopleRows = [
        person(1, "mia", "Mia", pnl: 4_210_000_000, bps: 2_100),
        person(2, "leo", "Leo", pnl: 3_180_000_000, bps: 1_840),
        person(3, "rex", "Rex", pnl: 2_640_000_000, bps: 1_590),
        person(4, "christelle", "Christelle", pnl: 1_975_000_000, bps: 1_320),
        person(5, "jordan", "Jordan", pnl: 1_540_000_000, bps: 1_180),
        person(6, "sam", "Sam", pnl: 880_000_000, bps: 680),
        person(7, "kai", "Kai", pnl: 610_000_000, bps: 520),
        viewer,
        person(9, "rosa", "Rosa", pnl: 320_000_000, bps: 240),
        person(10, "nora", "Nora", pnl: 245_000_000, bps: 160),
        person(11, "theo", "Theodora Papadopoulos", pnl: -38_000_000, bps: -90),
    ]

    private static let cabalRows = [
        cabal(1, "long-game", "Long Game", pnl: 6_240_000_000, bps: 1_820),
        cabal(2, "night-owls", "Night Owls", pnl: 3_905_000_000, bps: 1_240),
        cabal(3, "quant-kids", "Quant Kids", pnl: 2_610_000_000, bps: 1_190),
        cabal(4, "dip-buyers", "Dip Buyers", pnl: 2_180_000_000, bps: 960),
        cabal(5, "weekend-club", "The Weekend Investors Club", pnl: -47_000_000, bps: -170),
    ]

    private static func person(_ rank: Int32, _ id: String, _ name: String, pnl: Int64, bps: Int64)
        -> Components.Schemas.LeaderboardRow
    {
        .sample(rank: rank, id: id, name: name, pnlMicros: pnl, returnBps: bps)
    }

    private static func cabal(_ rank: Int32, _ id: String, _ name: String, pnl: Int64, bps: Int64)
        -> Components.Schemas.LeaderboardRow
    {
        .sample(rank: rank, id: id, name: name, kind: .cabal, pnlMicros: pnl, returnBps: bps)
    }
}

final class LeaderboardSampleHarnessEntry: SampleHarnessEntry {
    @MainActor
    override class func root(arguments: [String], auth: PrivyAuthService) -> AnyView? {
        return scenarioRoot(
            LeaderboardSampleScenario.self, flag: LeaderboardSampleScenario.launchArgument, arguments: arguments
        ) { scenario in
            SampleAPIProtocol.install(scenario.script)
            return AnyView(
                SampleAppFrame(auth: auth, tab: .cabals, routes: [LeaderboardRoute(board: scenario.board)]))
        }
    }
}

final class LeaderboardFlowHarnessEntry: SampleHarnessEntry {
    @MainActor
    override class func root(arguments: [String], auth: PrivyAuthService) -> AnyView? {
        guard Flow19aScenario.matching(arguments) != nil || Flow19bScenario.matching(arguments) != nil else {
            return nil
        }
        SampleAPIProtocol.install(LeaderboardSampleScenario.error.script)
        return AnyView(SampleAppFrame(auth: auth, tab: .cabals, routes: [LeaderboardRoute()]))
    }
}
#endif
