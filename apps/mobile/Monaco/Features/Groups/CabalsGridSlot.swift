import MonacoCore
import SwiftUI

enum CabalsGridSlot: CabalsTabSection {
    static let isLive = true

    static func body(for context: Void) -> some View {
        CabalsGridSection()
    }
}

enum CabalsTabActions {
    @MainActor
    static func perform(
        _ kind: CabalMenuAction.Kind, on tile: CabalTile, navigator: AppNavigator, invite: (CabalTile) -> Void
    ) {
        Haptics.selection()
        switch kind {
        case .vote(let proposalID): navigator.presentVoteHold(proposalID: proposalID, pick: nil)
        case .openCabal: navigator.open(CabalRoute(id: tile.id), in: .cabals)
        case .fund: navigator.open(FundRoute(cabalID: tile.id, cabalName: tile.name), in: .cabals)
        case .propose: navigator.open(ProposeRoute(cabalID: tile.id), in: .cabals)
        case .invite: invite(tile)
        case .share: navigator.open(ShareRoute(.stake(cabalID: tile.id)), in: .cabals)
        }
    }
}

extension View {
    func cabalInviteSheet(_ inviting: Binding<CabalTile?>) -> some View {
        sheet(item: inviting) { tile in
            CabalInviteHost(cabalID: tile.id)
        }
    }
}

enum CabalsGridMetrics {
    static let crest: CGFloat = 60
    static let placeholders = 2
}

struct CabalsGridSection: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(CabalsTabStore.self) private var store
    @Environment(\.homeVoteNeeds) private var needs
    @Environment(\.accountRestricted) private var accountRestricted
    @State private var answering: CabalInviteTile?
    @State private var inviting: CabalTile?
    #if DEBUG
    @State private var sampleMenu: CabalTile?
    #endif

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if let content = store.content, !content.isEmpty {
                MonacoSectionHeader("My cabals")
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                scroller {
                    ForEach(content.invites) { invited($0) }
                    ForEach(store.tiles) { cell($0) }
                }
            } else if store.content == nil, !store.hasFailed {
                MonacoSectionHeader("My cabals")
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                scroller {
                    ForEach(0..<CabalsGridMetrics.placeholders, id: \.self) { _ in
                        SkeletonBlock(height: CabalCoverCardMetrics.height, radius: MonacoTheme.Radius.card)
                            .frame(width: CabalCoverCardMetrics.scrollerWidth)
                    }
                }
                .accessibilityElement(children: .ignore)
                .accessibilityLabel("Loading your cabals")
                .accessibilityIdentifier("cabals-list-loading")
            }
            emptyState
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("cabals-grid")
        .sheet(item: $answering) { tile in
            CabalInviteAnswerSheet(invite: tile.invite) {
                answering = nil
                Task { await store.tab.load() }
            }
        }
        .cabalInviteSheet($inviting)
        #if DEBUG
        .fullScreenCover(item: $sampleMenu) { tile in
            CabalContextMenuSampleSheet(
                tile: tile, votes: needs?.byCabal[tile.id] ?? 0, actions: menuActions(tile)
            ) { action in
                sampleMenu = nil
                perform(action, on: tile)
            }
            .presentationBackground(.clear)
        }
        .task(id: store.tiles.first?.id) {
            guard CabalsTabSampleData.scenario == .fMenu, sampleMenu == nil else { return }
            sampleMenu = store.tiles.first
        }
        #endif
    }

    @ViewBuilder private var emptyState: some View {
        if let content = store.content, content.isEmpty {
            EmptyState(
                title: "Your cabal starts here",
                message: accountRestricted
                    ? "Open a shared invitation to join a cabal." : "Create a cabal or open a shared invitation.",
                actionTitle: accountRestricted ? nil : "Create a cabal",
                systemImage: MonacoIcon.cabals.symbol,
                secondaryActionTitle: accountRestricted ? nil : "Find a cabal",
                action: accountRestricted ? nil : { environment.navigator.open(CreateCabalRoute(), in: .cabals) },
                secondaryAction: accountRestricted
                    ? nil : { environment.navigator.open(DiscoverCabalsRoute(query: ""), in: .cabals) }
            )
            .accessibilityIdentifier("cabals-list-empty")
        } else if store.hasFailed {
            EmptyState(
                title: "Couldn't load this view",
                message: "Your existing information hasn't been changed. Try again when your connection is available.",
                actionTitle: "Try again", actionIdentifier: "cabals-list-retry",
                systemImage: MonacoIcon.offline.symbol,
                action: { Task { await store.tab.load() } }
            )
        }
    }

    private func scroller(@ViewBuilder content: () -> some View) -> some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: CabalCoverCardMetrics.scrollerGap) { content() }
                .fixedSize(horizontal: false, vertical: true)
                .padding(.horizontal, MonacoTheme.Space.gutter)
                .padding(.vertical, MonacoTheme.Space.xs)
        }
    }

    private func menuActions(_ tile: CabalTile) -> [CabalMenuAction] {
        CabalMenuActions.actions(
            canVote: tile.canVote, restricted: accountRestricted,
            waiting: store.votes.rows.filter { $0.cabalID == tile.id })
    }

    private func perform(_ action: CabalMenuAction, on tile: CabalTile) {
        CabalsTabActions.perform(action.kind, on: tile, navigator: environment.navigator) { inviting = $0 }
    }

    private func cell(_ tile: CabalTile) -> some View {
        let votes = needs?.byCabal[tile.id] ?? 0
        return Button {
            Haptics.selection()
            environment.navigator.open(CabalRoute(id: tile.id), in: .cabals)
        } label: {
            CabalCoverCard(
                id: tile.id, name: tile.name, pictureURL: tile.pictureURL,
                members: CabalCopy.memberCount(tile.memberCount), faces: tile.faces,
                trailing: tile.isFunded
                    ? .result(pnl: tile.pnlText, percent: tile.returnText)
                    : .note(CabalsTabCopy.notFunded),
                votes: votes
            )
            .frame(width: CabalCoverCardMetrics.scrollerWidth)
        }
        .buttonStyle(.plain)
        .draggable(tile.id)
        .contextMenu {
            CabalContextMenuItems(actions: menuActions(tile)) { perform($0, on: tile) }
        } preview: {
            CabalContextMenuPreview(tile: tile, votes: votes)
        }
        .dropDestination(for: String.self) { ids, _ in
            guard let dragged = ids.first, dragged != tile.id else { return false }
            Task { await store.order.move(dragged, before: tile.id) }
            return true
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Self.spoken(tile, votes: votes))
        .accessibilityAddTraits(.isButton)
        .accessibilityAction(named: "Move earlier") { Task { await store.order.moveEarlier(tile.id) } }
        .accessibilityAction(named: "Move later") { Task { await store.order.moveLater(tile.id) } }
        .accessibilityIdentifier("cabals-tile-\(tile.id)")
    }

    static func spoken(_ tile: CabalTile, votes: Int) -> String {
        var parts = [tile.shortName, CabalCopy.memberCount(tile.memberCount)]
        if tile.isFunded { parts.append(PnLSpeech.dollars(tile.pnlText)) }
        parts.append(tile.spokenReturn)
        if votes > 0 { parts.append(votes == 1 ? "1 vote waiting" : "\(votes) votes waiting") }
        if let unread = CabalsTabCopy.unread(tile.unreadCount) { parts.append(unread) }
        return parts.joined(separator: ", ")
    }

    private func invited(_ tile: CabalInviteTile) -> some View {
        Button {
            answering = tile
        } label: {
            CabalCoverCard(
                id: tile.invite.cabalID, name: tile.invite.cabalName, pictureURL: tile.invite.pictureURL,
                members: nil, faces: [], trailing: .note(CabalsTabCopy.invited)
            )
            .frame(width: CabalCoverCardMetrics.scrollerWidth)
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(tile.shortName), invited")
        .accessibilityAddTraits(.isButton)
        .accessibilityIdentifier("cabals-invited-\(tile.id)")
    }
}

private struct CabalCrestBadge: ViewModifier {
    let votes: Int

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    func body(content: Content) -> some View {
        if dynamicTypeSize.isAccessibilitySize, let text = CrestMetrics.badgeText(votes) {
            HStack(alignment: .top, spacing: MonacoTheme.Space.xs) {
                content
                Text(text)
                    .font(MonacoTheme.Typo.captionStrong)
                    .foregroundStyle(MonacoTheme.voteNeededLabel)
                    .lineLimit(1)
                    .padding(.horizontal, MonacoTheme.Space.xs)
                    .frame(minWidth: CrestMetrics.badgeHeight, minHeight: CrestMetrics.badgeHeight)
                    .background(MonacoTheme.voteNeededFill, in: Capsule())
                    .accessibilityHidden(true)
            }
        } else {
            content.crestBadge(votes)
        }
    }
}

extension View {
    func cabalCrestBadge(_ votes: Int) -> some View {
        modifier(CabalCrestBadge(votes: votes))
    }
}
