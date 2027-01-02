import MonacoCore
import SwiftUI

nonisolated struct LeaderboardRoute: AppRoute {
    let board: LeaderboardBoardKind
    let range: LeaderboardRange

    init(board: LeaderboardBoardKind = .people, range: LeaderboardRange = .oneMonth) {
        self.board = board
        self.range = LeaderboardRange.boardPeriods.contains(range) ? range : .all
    }

    @MainActor func destination() -> some View {
        LeaderboardView(board: board, range: range)
    }
}
