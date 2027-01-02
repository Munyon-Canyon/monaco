import MonacoAPI
import MonacoCore
import SwiftUI

enum ProfileTabsSelection: String, Hashable, CaseIterable {
    case portfolio
    case posts

    var title: String {
        switch self {
        case .portfolio: "Portfolio"
        case .posts: "Posts"
        }
    }
}

struct ProfileTabs<Portfolio: View>: View {
    let person: ProfilePerson
    let ids: ProfileIDs
    let posts: MemberActivityModel?
    let emptyPosts: String?
    @ViewBuilder let portfolio: Portfolio

    @Environment(\.profilePresets) private var presets
    @State private var picked: ProfileTabsSelection?

    private var selection: ProfileTabsSelection { picked ?? presets.tab }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            MonacoUnderlineTabs(
                ProfileTabsSelection.allCases, selection: Binding(get: { selection }, set: { picked = $0 }),
                identifier: { $0 == .portfolio ? ids.portfolioTab : ids.postsTab }, label: \.title)
            switch selection {
            case .portfolio:
                portfolio.padding(.top, MonacoTheme.Space.l)
            case .posts:
                ProfilePosts(person: person, prefix: ids.list, model: posts, empty: emptyPosts)
            }
        }
    }
}

private struct ProfilePosts: View {
    let person: ProfilePerson
    let prefix: String
    let model: MemberActivityModel?
    let empty: String?

    var body: some View {
        switch model?.state ?? .loading {
        case .idle, .loading:
            MonacoRowSkeleton(rows: 3, markShape: .circle)
                .accessibilityIdentifier("\(prefix)-activity-loading")
        case .failed:
            ProfileListFailure(identifier: "\(prefix)-activity-error") { Task { await model?.load() } }
        case .loaded(let rows) where rows.isEmpty:
            EmptyState(title: "Nothing yet", message: empty)
                .padding(.vertical, MonacoTheme.Space.l)
                .frame(maxWidth: .infinity)
                .accessibilityIdentifier("\(prefix)-activity-empty")
        case .loaded(let rows):
            LazyVStack(spacing: 0) {
                ForEach(Array(rows.enumerated()), id: \.element.id) { index, row in
                    ProfilePostRow(person: person, row: row, isLast: index == rows.count - 1)
                        .accessibilityIdentifier("\(prefix)-activity-row-\(index)")
                        .onAppear {
                            guard model?.hasMore == true, index == rows.count - 1 else { return }
                            Task { await model?.loadMore() }
                        }
                }
            }
        }
    }
}

struct ProfileListFailure: View {
    let identifier: String
    let retry: () -> Void

    var body: some View {
        EmptyState(
            title: "Couldn't load this", actionTitle: "Try again", actionIdentifier: identifier, action: retry
        )
        .padding(.vertical, MonacoTheme.Space.l)
        .frame(maxWidth: .infinity)
    }
}

private struct ProfilePostRow: View {
    let person: ProfilePerson
    let row: MemberActivityRow
    let isLast: Bool

    private var route: AnyAppRoute? {
        switch row.destination {
        case .proposal(let id): AnyAppRoute(ProposalRoute(proposalID: id))
        case .board: AnyAppRoute(LeaderboardRoute(board: .people, range: .oneMonth))
        case .none: nil
        }
    }

    var body: some View {
        Group {
            if let route {
                NavigationLink(value: route) { content }
                    .buttonStyle(.monacoRow)
            } else {
                content
            }
        }
        .accessibilityElement(children: .combine)
    }

    private var content: some View {
        HStack(alignment: .top, spacing: MonacoTheme.Space.sm) {
            MonacoAvatar(photoURL: person.photoURL, displayName: person.name, size: .row, seed: person.userID)
            VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
                ViewThatFits(in: .horizontal) {
                    HStack(alignment: .firstTextBaseline, spacing: MonacoTheme.Space.s) { heading(lines: 1) }
                    VStack(alignment: .leading, spacing: 0) { heading(lines: nil) }
                }
                Text(row.title)
                    .font(MonacoTheme.Typo.body)
                    .foregroundStyle(MonacoTheme.primaryText)
                    .multilineTextAlignment(.leading)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .padding(.vertical, MonacoTheme.Space.sm)
        .contentShape(Rectangle())
        .overlay(alignment: .bottom) {
            if !isLast { MonacoRule().padding(.horizontal, MonacoTheme.Space.gutter) }
        }
    }

    @ViewBuilder private func heading(lines: Int?) -> some View {
        Text(person.name)
            .font(MonacoTheme.Typo.headline)
            .foregroundStyle(MonacoTheme.primaryText)
            .lineLimit(lines)
            .monacoPrivate()
        Text("\(row.subtitle) \u{00B7} \(row.time)")
            .font(MonacoTheme.Typo.subhead)
            .foregroundStyle(MonacoTheme.secondaryText)
            .lineLimit(lines)
    }
}

struct ProfileCabals<Row: Identifiable & Equatable & Sendable, RowView: View, Empty: View>: View {
    let state: LoadState<[Row]>
    let prefix: String
    let retry: () -> Void
    @ViewBuilder let row: (Row, Bool) -> RowView
    @ViewBuilder let empty: Empty

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            MonacoSectionHeader("Cabals")
                .padding(.horizontal, MonacoTheme.Space.gutter)
            switch state {
            case .idle, .loading:
                MonacoRowSkeleton(rows: 3).accessibilityIdentifier("\(prefix)-cabals-loading")
            case .failed:
                ProfileListFailure(identifier: "\(prefix)-cabals-error", retry: retry)
            case .loaded(let rows) where rows.isEmpty:
                empty
                    .padding(.vertical, MonacoTheme.Space.l)
                    .frame(maxWidth: .infinity)
            case .loaded(let rows):
                MonacoGroupedList {
                    ForEach(rows) { item in row(item, item.id == rows.last?.id) }
                }
            }
        }
    }
}
