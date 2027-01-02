import MonacoCore
import SwiftUI

extension EnvironmentValues {
    @Entry var profileBarTop: CGFloat = 0
    @Entry var profilePresets = ProfilePresets()
}

struct ProfilePresets {
    var showsFacePicker = false
    var tab = ProfileTabsSelection.portfolio
}

enum ProfileIdentityMetrics {
    static let photo = MonacoAvatarSize.large.rawValue
    static let coverOverlap: CGFloat = 32
    static let countsGap: CGFloat = 18
    static let nameSkeleton: CGFloat = 140
    static let handleSkeleton: CGFloat = 80
}

struct ProfileIDs {
    let card: String
    let name: String
    let handle: String
    let bio: String
    let followCounts: String
    let followers: String
    let following: String
    let portfolioTab: String
    let postsTab: String
    let list: String

    static let own = ProfileIDs(
        card: "profile-card", name: "profile-display-name", handle: "profile-handle", bio: "profile-bio",
        followCounts: "profile-follow-counts", followers: "profile-followers", following: "profile-following",
        portfolioTab: "profile-tab-portfolio", postsTab: "profile-tab-posts", list: "profile")
    static let other = ProfileIDs(
        card: "user-profile-card", name: "user-profile-name", handle: "user-profile-handle",
        bio: "user-profile-bio", followCounts: "user-profile-follow-counts", followers: "user-profile-followers",
        following: "user-profile-following", portfolioTab: "user-profile-tab-portfolio",
        postsTab: "user-profile-tab-posts", list: "user-profile")
}

struct ProfilePerson: Equatable {
    var userID: String
    var name: String
    var handle: String?
    var photoURL: String?
    var bio: String?
    var followers: Int?
    var following: Int?
}

struct ProfileIdentity<Photo: View, Action: View>: View {
    let person: ProfilePerson
    let ids: ProfileIDs
    @ViewBuilder let photo: Photo
    @ViewBuilder let action: Action

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            ProfileCover(userID: person.userID)
            VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
                HStack(alignment: .bottom, spacing: MonacoTheme.Space.s) {
                    photo.padding(.top, -ProfileIdentityMetrics.coverOverlap)
                    Spacer(minLength: 0)
                    action
                }
                .padding(.bottom, MonacoTheme.Space.s)
                Text(person.name)
                    .font(MonacoTheme.Typo.title)
                    .foregroundStyle(MonacoTheme.primaryText)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityAddTraits(.isHeader)
                    .accessibilityIdentifier(ids.name)
                    .monacoPrivate()
                    .background {
                        GeometryReader { proxy in
                            Color.clear.preference(
                                key: CabalHeaderNameBottom.self, value: proxy.frame(in: .global).maxY)
                        }
                    }
                if let handle = person.handle, !handle.isEmpty {
                    Text("@\(handle)")
                        .font(MonacoTheme.Typo.subhead)
                        .foregroundStyle(MonacoTheme.secondaryText)
                        .accessibilityIdentifier(ids.handle)
                        .monacoPrivate()
                }
                if let followers = person.followers, let following = person.following {
                    ProfileFollowCounts(
                        person: person, followers: followers, following: following, ids: ids
                    )
                    .padding(.vertical, -MonacoTheme.Space.xs)
                }
                if let bio = person.bio {
                    Text(bio)
                        .font(MonacoTheme.Typo.body)
                        .foregroundStyle(MonacoTheme.primaryText)
                        .fixedSize(horizontal: false, vertical: true)
                        .padding(.top, MonacoTheme.Space.s)
                        .accessibilityIdentifier(ids.bio)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, MonacoTheme.Space.gutter)
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier(ids.card)
    }
}

private struct ProfileCover: View {
    let userID: String
    @Environment(\.profileBarTop) private var barTop

    var body: some View {
        CabalCover(cabalId: userID, tint: .forGroupId(userID), pictureURL: nil, style: .banner)
            .padding(.top, -barTop)
            .accessibilityHidden(true)
    }
}

private struct ProfileFollowCounts: View {
    let person: ProfilePerson
    let followers: Int
    let following: Int
    let ids: ProfileIDs

    var body: some View {
        ViewThatFits(in: .horizontal) {
            HStack(spacing: ProfileIdentityMetrics.countsGap) { links }
            VStack(alignment: .leading, spacing: 0) { links }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier(ids.followCounts)
    }

    @ViewBuilder private var links: some View {
        link(followers, FollowCountFormatter.followersNoun(followers), .followers, id: ids.followers)
        link(following, "following", .following, id: ids.following)
    }

    private func link(_ count: Int, _ noun: String, _ kind: FollowListKind, id: String) -> some View {
        NavigationLink(value: AnyAppRoute(FollowListRoute(userID: person.userID, name: person.name, kind: kind))) {
            HStack(spacing: MonacoTheme.Space.xs) {
                Text(FollowCountFormatter.count(count))
                    .font(MonacoTheme.Typo.subheadStrong)
                    .foregroundStyle(MonacoTheme.primaryText)
                Text(noun)
                    .font(MonacoTheme.Typo.body)
                    .foregroundStyle(MonacoTheme.secondaryText)
            }
            .frame(minHeight: MonacoButtonMetrics.hitTarget)
            .contentShape(Rectangle())
            .accessibilityElement(children: .combine)
        }
        .buttonStyle(.monacoPlain)
        .accessibilityIdentifier(id)
    }
}

struct ProfileIdentitySkeleton: View {
    let userID: String
    let label: String
    let identifier: String

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            ProfileCover(userID: userID)
            VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
                SkeletonBlock(
                    width: ProfileIdentityMetrics.photo, height: ProfileIdentityMetrics.photo,
                    radius: ProfileIdentityMetrics.photo / 2
                )
                .padding(.top, -ProfileIdentityMetrics.coverOverlap)
                Text(" ").font(MonacoTheme.Typo.title).skeletonBar(width: ProfileIdentityMetrics.nameSkeleton)
                Text(" ").font(MonacoTheme.Typo.subhead).skeletonBar(width: ProfileIdentityMetrics.handleSkeleton)
            }
            .padding(.horizontal, MonacoTheme.Space.gutter)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(label)
        .accessibilityIdentifier(identifier)
    }
}

private struct ProfilePage: ViewModifier {
    let title: String
    @State private var barTop: CGFloat = 0
    @State private var nameBottom: CGFloat?

    private var isShown: Bool { CabalHeaderTitle.isShown(nameBottom: nameBottom, barBottom: barTop) }

    func body(content: Content) -> some View {
        content
            .environment(\.profileBarTop, barTop)
            .onPreferenceChange(CabalHeaderNameBottom.self) { nameBottom = $0 }
            .onGeometryChange(for: CGFloat.self) {
                $0.safeAreaInsets.top
            } action: {
                barTop = $0
            }
            .navigationTitle(title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .principal) {
                    Text(title)
                        .font(MonacoTheme.Typo.headline)
                        .foregroundStyle(MonacoTheme.primaryText)
                        .lineLimit(1)
                        .opacity(isShown ? 1 : 0)
                        .animation(.easeOut(duration: 0.15), value: isShown)
                        .accessibilityHidden(!isShown)
                        .monacoPrivate()
                }
            }
    }
}

extension View {
    func profilePage(title: String) -> some View {
        modifier(ProfilePage(title: title))
    }
}
