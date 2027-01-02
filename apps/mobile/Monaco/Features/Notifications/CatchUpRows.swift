import MonacoAPI
import MonacoCore
import SwiftUI

struct CatchUpRowActions {
    let vote: (Components.Schemas.CatchUpItem) -> Void
    let open: (Components.Schemas.CatchUpItem) -> Void
    let join: (Components.Schemas.CatchUpItem) -> Void
    let clear: (Components.Schemas.CatchUpItem) -> Void
}

extension View {
    func catchUpListRow() -> some View {
        listRowInsets(EdgeInsets())
            .listRowSeparator(.hidden)
            .listRowBackground(Color.clear)
    }
}

struct CatchUpSection: View {
    let title: String
    let identifier: String
    let items: [Components.Schemas.CatchUpItem]
    let now: Date
    let actions: CatchUpRowActions?
    var openDeck: (() -> Void)?

    var body: some View {
        if !items.isEmpty {
            header
                .padding(.horizontal, MonacoTheme.Space.gutter)
                .accessibilityIdentifier("catch-up-section-\(identifier)")
                .catchUpListRow()
            ForEach(items, id: \.key) { item in
                CatchUpRow(item: item, now: now, actions: actions).catchUpListRow()
            }
        }
    }

    private var header: some View {
        MonacoSectionHeader(
            title, trailing: openDeck.map { _ in CatchUpCopy.oneByOne }, actionIdentifier: "catch-up-one-by-one",
            action: openDeck
        )
        .linkAction()
    }
}

struct CatchUpRow: View {
    let item: Components.Schemas.CatchUpItem
    let now: Date
    let actions: CatchUpRowActions?

    private static let pictureSize: CGFloat = 40

    @Environment(\.calendar) private var calendar
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        if let actions {
            active(actions)
        } else {
            rowLayout {
                content
                picture
            }
            .modifier(CatchUpRowFrame())
            .accessibilityElement(children: .combine)
            .accessibilityIdentifier("catch-up-row-\(item.key)")
        }
    }

    private var rowLayout: AnyLayout {
        dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: MonacoTheme.Space.sm))
            : AnyLayout(HStackLayout(spacing: MonacoTheme.Space.sm))
    }

    private func active(_ actions: CatchUpRowActions) -> some View {
        rowLayout {
            Button {
                actions.open(item)
            } label: {
                content
                    .frame(minHeight: MonacoButtonMetrics.hitTarget)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.monacoPlain)
            .accessibilityLabel(CatchUpCopy.accessibilityLabel(item, now: now, calendar: calendar))
            .accessibilityIdentifier("catch-up-row-\(item.key)")
            trailing(actions)
        }
        .modifier(CatchUpRowFrame())
        .swipeActions(edge: .leading, allowsFullSwipe: true) {
            Button {
                actions.clear(item)
            } label: {
                Label(CatchUpCopy.clearAction, systemImage: "checkmark")
            }
            .tint(MonacoTheme.brandFill)
        }
        .accessibilityAction(named: CatchUpCopy.clearAction) { actions.clear(item) }
    }

    private var content: some View {
        HStack(spacing: MonacoTheme.Space.sm) {
            face.accessibilityHidden(true)
            sentence
                .monacoPrivate()
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
        }
    }

    private var sentence: some View {
        let words = CatchUpSentence(item)
        let time = CatchUpCopy.rowTime(item.at, now: now, calendar: calendar)
        return
            (Text(words.name).fontWeight(.semibold) + Text(" \(words.rest) ")
            + Text(time).foregroundStyle(MonacoTheme.secondaryText))
            .font(MonacoTheme.Typo.body)
            .foregroundStyle(MonacoTheme.primaryText)
            .multilineTextAlignment(.leading)
    }

    @ViewBuilder private var face: some View {
        switch item.kind {
        case .result:
            CabalMark(
                groupId: item.cabal?.id ?? "", name: item.cabal?.name ?? "", size: MonacoRowLayout.baseMarkSize,
                pictureUrl: item.cabal?.pictureUrl)
        case .waitingVote:
            avatar(item.proposal?.proposer)
        case .reply, .mention, .invite:
            avatar(item.actor)
        }
    }

    private func avatar(_ person: Components.Schemas.CatchUpPerson?) -> some View {
        MonacoAvatar(
            photoURL: person?.photoUrl, displayName: person?.name ?? "", size: MonacoRowLayout.baseMarkSize,
            seed: person?.id ?? "")
    }

    @ViewBuilder private var picture: some View {
        if item.kind == .result, let proposal = item.proposal, !proposal.symbol.isEmpty {
            StockMark(
                symbol: CatchUpCopy.symbol(proposal), size: Self.pictureSize,
                logoURL: proposal.assetLogoUrl.flatMap(URL.init(string:))
            )
            .accessibilityHidden(true)
        }
    }

    @ViewBuilder private func trailing(_ actions: CatchUpRowActions) -> some View {
        switch item.kind {
        case .waitingVote:
            Button("Vote") { actions.vote(item) }
                .buttonStyle(.monacoCompactProminent)
                .accessibilityIdentifier("catch-up-vote-\(item.key)")
        case .invite:
            Button("Join") { actions.join(item) }
                .buttonStyle(.monacoCompact)
                .accessibilityIdentifier("catch-up-join-\(item.key)")
        case .reply, .mention, .result:
            picture
        }
    }
}

private struct CatchUpRowFrame: ViewModifier {
    func body(content: Content) -> some View {
        content
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .padding(.vertical, RankedRowMetrics.verticalPadding)
    }
}
