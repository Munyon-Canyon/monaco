import MonacoCore
import SwiftUI

enum CabalsTopSlot: CabalsTabSection {
    static let isLive = true

    static func body(for context: Void) -> some View {
        CabalsTopSection()
    }
}

struct CabalsTopSection: View {
    @Environment(CabalsTabStore.self) private var store
    @Environment(AppEnvironment.self) private var environment

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            switch store.top.phase {
            case .hidden:
                EmptyView()
            case .loading:
                if !store.hasFailed {
                    header
                    SkeletonBlock(height: CabalCoverCardMetrics.height, radius: MonacoTheme.Radius.card)
                        .accessibilityHidden(true)
                }
            case .ready(let tiles):
                header
                VStack(spacing: MonacoTheme.Space.sm) {
                    ForEach(tiles) { card($0) }
                }
            }
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("cabals-top")
    }

    private var header: some View {
        MonacoSectionHeader("Top cabals", trailing: "Leaderboard", actionIdentifier: "cabals-top-leaderboard") {
            environment.navigator.open(LeaderboardRoute(board: .cabals, range: .oneMonth), in: .cabals)
        }
        .linkAction()
    }

    private func card(_ tile: CabalsTopTile) -> some View {
        let members = tile.crowd.map { CabalCopy.memberCount($0.memberCount) }
        return Button {
            Haptics.selection()
            environment.navigator.open(CabalRoute(id: tile.id), in: .cabals)
        } label: {
            CabalCoverCard(
                id: tile.id, name: tile.name, pictureURL: tile.pictureURL, members: members,
                faces: tile.crowd?.faces ?? [],
                trailing: .result(pnl: tile.pnlText, percent: tile.returnText))
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(
            [tile.name, members, PnLSpeech.dollars(tile.pnlText), PnLSpeech.percent(tile.returnText)]
                .compactMap { $0 }.joined(separator: ", ")
        )
        .accessibilityAddTraits(.isButton)
        .accessibilityIdentifier("cabals-top-tile-\(tile.id)")
    }
}
