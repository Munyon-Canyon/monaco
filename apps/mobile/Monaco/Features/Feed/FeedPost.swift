import MonacoAPI
import MonacoCore
import SwiftUI

struct FeedPost<Foot: View>: View {
    let item: Components.Schemas.FeedItem
    let now: Date
    var isLifted = false
    var opensPost = true
    var actions: [PeekAction] = []
    @ViewBuilder let foot: Foot

    @Environment(AppEnvironment.self) private var environment

    var body: some View {
        let facts = FeedPostFacts(item, now: now)
        VStack(alignment: .leading, spacing: 0) {
            link {
                HStack(alignment: .top, spacing: FeedPostMetrics.gap) {
                    FeedPostLead(lead: facts.lead)
                    FeedPostBody(facts: facts, itemID: item.id, isBare: isLifted)
                }
                .contentShape(Rectangle())
            }
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(facts.spoken)
            .accessibilityIdentifier("feed-cell-\(item.id)")
            .accessibilityActions {
                ForEach(actions) { action in
                    Button(action.title) { action.perform() }
                }
                openActions(facts)
            }
            foot
                .padding(.leading, FeedPostMetrics.lead + FeedPostMetrics.gap)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .contain)
    }

    @ViewBuilder private func link<Content: View>(@ViewBuilder _ content: () -> Content) -> some View {
        if opensPost {
            NavigationLink(value: FeedDestination.destination(for: item).route) { content() }
                .buttonStyle(.monacoPlain)
        } else {
            content()
        }
    }

    @ViewBuilder private func openActions(_ facts: FeedPostFacts) -> some View {
        if let symbol = item.symbol, !symbol.isEmpty {
            Button("Open \(facts.companyName ?? AssetSymbolFormatter.display(symbol))") {
                open(AssetRoute(symbol: symbol, seed: AssetSeed(item)))
            }
        }
        if let cabalID = item.cabalId, let cabalName = item.cabalName {
            Button("Open \(cabalName)") { open(CabalRoute(id: cabalID)) }
        }
    }

    private func open(_ route: some AppRoute) {
        environment.navigator.open(route, in: .home)
    }
}

extension FeedDestination {
    var route: AnyAppRoute {
        switch self {
        case .proposal(let proposalID): AnyAppRoute(ProposalRoute(proposalID: proposalID))
        case .post(let itemID): AnyAppRoute(FeedItemRoute(itemID: itemID))
        }
    }
}

struct FeedPostLead: View {
    let lead: FeedPostFacts.Lead
    var size = FeedPostMetrics.lead

    var body: some View {
        switch lead {
        case .person(let name, let photoURL, let userID):
            MonacoAvatar(photoURL: photoURL, displayName: name, size: size, seed: userID)
        case .cabal(let name, let pictureURL, let cabalID):
            CabalMark(groupId: cabalID ?? name, name: name, size: size, pictureUrl: pictureURL)
        }
    }
}

private struct FeedPostBody: View {
    let facts: FeedPostFacts
    let itemID: String
    let isBare: Bool

    private static let wordLines = 3

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            header
            if let words = facts.words {
                Text(words)
                    .font(MonacoTheme.Typo.body)
                    .lineSpacing(CommentThreadLayout.lineSpacing)
                    .foregroundStyle(MonacoTheme.bodyText)
                    .lineLimit(Self.wordLines)
                    .multilineTextAlignment(.leading)
                    .fixedSize(horizontal: false, vertical: true)
                    .monacoPrivateFigure()
                    .accessibilityIdentifier("feed-words-\(itemID)")
            }
            if let trade = facts.trade {
                FeedTradeBox(trade: trade, isBare: isBare)
                    .padding(.top, MonacoTheme.Space.sm)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var header: some View {
        let isLarge = dynamicTypeSize.isAccessibilitySize
        let layout =
            isLarge
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 0))
            : AnyLayout(HStackLayout(alignment: .firstTextBaseline, spacing: MonacoTheme.Space.s))
        return layout {
            Text(facts.name)
                .font(MonacoTheme.Typo.headline)
                .foregroundStyle(MonacoTheme.primaryText)
                .layoutPriority(1)
            Text(facts.place)
                .font(MonacoTheme.Typo.subhead)
                .foregroundStyle(MonacoTheme.secondaryText)
        }
        .lineLimit(isLarge ? nil : 1)
        .monacoPrivate()
    }
}
