import MonacoCore
import SwiftUI

struct FeedPeople: View {
    let model: FeedPeopleModel

    private static let avatar: CGFloat = 44
    private static let skeletonRows = 4

    @Environment(ToastCenter.self) private var toasts
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
            Text("Follow a few people")
                .font(MonacoTheme.Typo.title)
                .foregroundStyle(MonacoTheme.primaryText)
                .fixedSize(horizontal: false, vertical: true)
                .padding(.horizontal, MonacoTheme.Space.xs)
                .accessibilityAddTraits(.isHeader)
            if model.people?.isEmpty != true, !model.didFail || model.people != nil { rows }
            NavigationLink(value: AnyAppRoute(InviteRoute())) {
                Label("Invite friends", systemImage: MonacoIcon.invite.symbol)
            }
            .buttonStyle(.monacoSecondary)
            .accessibilityIdentifier("feed-invite")
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .padding(.vertical, MonacoTheme.Space.s)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("feed-people")
        .task { await model.load() }
        .onChange(of: model.failureTick) { _, _ in
            if let error = model.lastError { toasts.show(error) }
        }
    }

    private var rows: some View {
        VStack(spacing: 0) {
            if let people = model.people {
                ForEach(people) { person in
                    row(person)
                    if person.id != people.last?.id { rule }
                }
            } else {
                ForEach(0..<Self.skeletonRows, id: \.self) { index in
                    skeleton
                    if index < Self.skeletonRows - 1 { rule }
                }
            }
        }
        .padding(.horizontal, MonacoTheme.Space.xs)
    }

    private var rule: some View {
        MonacoRule(color: MonacoTheme.hairline)
            .padding(.leading, Self.avatar + MonacoTheme.Space.sm)
            .padding(.trailing, -MonacoTheme.Space.xs)
    }

    private func row(_ person: FeedPerson) -> some View {
        let layout =
            dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: MonacoTheme.Space.s))
            : AnyLayout(HStackLayout(spacing: MonacoTheme.Space.sm))
        return layout {
            NavigationLink(
                value: AnyAppRoute(
                    UserProfileRoute(
                        userID: person.id,
                        preview: UserPreview(
                            displayName: person.name, handle: person.handle, photoURL: person.photoURL)))
            ) {
                HStack(spacing: MonacoTheme.Space.sm) {
                    MonacoAvatar(
                        photoURL: person.photoURL, displayName: person.name, size: Self.avatar, seed: person.id)
                    VStack(alignment: .leading, spacing: 0) {
                        Text(person.name)
                            .font(MonacoTheme.Typo.headline)
                            .foregroundStyle(MonacoTheme.primaryText)
                        Text(person.note)
                            .font(MonacoTheme.Typo.subhead)
                            .foregroundStyle(MonacoTheme.secondaryText)
                    }
                    .monacoPrivate()
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.monacoPlain)
            .accessibilityElement(children: .combine)
            .accessibilityIdentifier("feed-person-\(person.id)")
            FeedFollowButton(
                isFollowing: person.followedByMe, isBusy: model.isToggling(person.id),
                identifier: "feed-follow-\(person.id)"
            ) { Task { await model.toggle(person.id) } }
        }
        .padding(.vertical, MonacoTheme.Space.sm)
    }

    private var skeleton: some View {
        HStack(spacing: MonacoTheme.Space.sm) {
            SkeletonBlock(width: Self.avatar, height: Self.avatar, radius: Self.avatar / 2)
            VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
                SkeletonFraction(SkeletonMetrics.rowSubtitleFraction) { SkeletonBar() }
                SkeletonFraction(SkeletonMetrics.rowTitleFraction) { SkeletonBar() }
            }
        }
        .padding(.vertical, MonacoTheme.Space.sm)
        .accessibilityHidden(true)
    }
}

struct FeedFollowButton: View {
    let isFollowing: Bool
    let isBusy: Bool
    let identifier: String
    let action: () -> Void

    var body: some View {
        Button(isFollowing ? "Following" : "Follow", action: action)
            .buttonStyle(.monacoCompact)
            .disabled(isBusy)
            .accessibilityIdentifier(identifier)
    }
}
