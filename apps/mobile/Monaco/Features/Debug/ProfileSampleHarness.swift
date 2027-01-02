#if DEBUG
import MonacoAPI
import MonacoCore
import SwiftUI
import UIKit

enum ProfileSampleScenario: String, CaseIterable {
    case placeholder
    case photo
    case ready
    case loss
    case failed
    case facePicker
    case tabsUnvalued
    case tabsStale
    case tabsSettling
    case tabsActivity
    case tabsEmpty
    case tabsError
    case empty
    case loading
    case error
    case race
    case raceAlone
    case raceLoading
    case raceError
    case followers
    case following
    case followersEmpty
    case followersLoading
    case followersError
    case personPublic
    case personFollowing
    case personPrivate
    case personNotFound
    case personError
    case personLoading
    case personChristelleActivity
    case personChristelleCabals
    case personUnranked
    case personBlocked
    case personViewer
    case editProfileReady
    case editProfileInvalid
    case editProfileSaving
    case editProfileSaved
    case editProfileSaveFailure
    case editProfileError
    case invite

    static func matching(_ arguments: [String]) -> ProfileSampleScenario? {
        guard let flag = arguments.firstIndex(of: "-MonacoProfileSample"),
            arguments.indices.contains(flag + 1)
        else { return nil }
        return ProfileSampleScenario(rawValue: arguments[flag + 1])
    }

    static let sampleBio = "Building things. Asking better questions."

    var routes: [any AppRoute] {
        switch self {
        case .race, .raceAlone, .raceLoading, .raceError: [FriendsRaceRoute()]
        case .followers, .followersEmpty, .followersLoading, .followersError:
            [FollowListRoute(userID: "sample-mia", name: "Mia", kind: .followers)]
        case .following: [FollowListRoute(userID: "sample-mia", name: "Mia", kind: .following)]
        case .personLoading:
            [
                UserProfileRoute(
                    userID: "sample-mia", preview: UserPreview(displayName: "Mia", handle: "mia", photoURL: nil))
            ]
        case .personChristelleActivity, .personChristelleCabals: [UserProfileRoute(userID: "sample-christelle")]
        case .personViewer: [UserProfileRoute(userID: "sample-user")]
        case .personPublic, .personFollowing, .personPrivate, .personNotFound, .personError, .personUnranked,
            .personBlocked:
            [UserProfileRoute(userID: "sample-mia")]
        default: editPresets == nil ? [] : [EditProfileRoute()]
        }
    }

    var opensOnPosts: Bool { self == .tabsActivity || self == .tabsEmpty || self == .personChristelleActivity }

    var editPresets: EditProfilePresets? {
        var presets = EditProfilePresets(sessions: .handlePreview(.available))
        switch self {
        case .editProfileReady: break
        case .editProfileInvalid: presets.handleDraft = "a!"
        case .editProfileSaving:
            presets.nameDraft = "Logan N"
            presets.phase = .saving
        case .editProfileSaved: presets.phase = .saved
        case .editProfileSaveFailure:
            presets.nameDraft = "Logan N"
            presets.saveName = RejectingNameStore()
        case .editProfileError: presets.loadFailed = true
        default: return nil
        }
        return presets
    }
}

private struct RejectingNameStore: DisplayNameSaving {
    func saveDisplayName(_ draft: String) async -> ProfileSaveOutcome {
        .failed("Couldn't save your name. Try again.")
    }
}

enum ProfileSampleCabals {
    static func cabal(_ ref: Components.Schemas.CabalRef, role: String = "member")
        -> Components.Schemas.MyCabal
    {
        Components.Schemas.MyCabal(
            id: ref.id, name: ref.name, pictureUrl: nil, status: "active", role: role, canVote: true, memberCount: 5,
            joinedAt: Date(timeIntervalSince1970: 0), pendingRequestCount: 0, unreadCount: 0)
    }

    static let quantKidsInvite = Components.Schemas.CabalInvite(
        requestId: "sample-invite",
        cabal: .init(
            id: Components.Schemas.CabalRef.sampleQuantKids.id, name: "Quant Kids", pictureUrl: nil, memberCount: 5),
        invitedBy: .init(userId: "sample-sam", handle: "sam", displayName: "Sam", photoUrl: nil),
        expiresAt: Date(timeIntervalSince1970: 1_791_590_400))
}

struct ProfileSampleHarness: View {
    let scenario: ProfileSampleScenario
    @ObservedObject var auth: PrivyAuthService
    @State private var store = AppSessionStore()

    var body: some View {
        SampleAppFrame(
            auth: auth, tab: .profile, routes: scenario.routes, store: store,
            session: { Self.fill($0, for: scenario) },
            sheet: scenario == .invite
                ? { AnyView(CabalInviteSheet(cabal: .sample(role: "creator"), mode: .share)) } : nil
        )
        .environment(
            \.profilePresets,
            ProfilePresets(
                showsFacePicker: scenario == .facePicker, tab: scenario.opensOnPosts ? .posts : .portfolio)
        )
        .environment(\.editProfilePresets, scenario.editPresets ?? EditProfilePresets())
    }

    private static func fill(_ session: AppSessionStore, for scenario: ProfileSampleScenario) {
        session.isLoading = false
        switch scenario {
        case .loading:
            session.isLoading = true
            return
        case .error:
            session.errorMessage = "Couldn't connect to Monaco."
            return
        default:
            break
        }

        let hasPhoto = scenario == .photo || scenario == .invite
        session.profile = sampleProfile(
            userID: "sample-user",
            displayName: "Logan Norman",
            photoURL: hasPhoto ? samplePhotoURL : nil,
            createdAt: ISO8601DateFormatter().date(from: "2026-10-01T14:30:00Z")
        )
        session.profile?.bio = ProfileSampleScenario.sampleBio

        session.hasLoaded = true
    }

    static func sampleProfile(userID: String, displayName: String, photoURL: URL?, createdAt: Date? = nil)
        -> SessionProfile
    {
        var profile = SessionProfile(Components.Schemas.Me.sample)
        profile.userID = userID
        profile.displayName = displayName
        profile.photoURL = photoURL
        if let createdAt { profile.createdAt = createdAt }
        return profile
    }

    static let samplePhotoURL = SampleImage.flat(.purple, name: "avatar")
}

private func apiScript(for scenario: ProfileSampleScenario) -> SampleAPIScript {
    var script = SampleAPIScript(mode: apiMode(for: scenario))
    script.user.displayName = "Logan"
    script.user.handle = "logan"
    script.user.bio = ProfileSampleScenario.sampleBio
    script.user.followingCount = 18
    script.pnlHistory = .sampleCurve(range: ._1m, count: 31)
    script.pnlHistory?.pnlMicros = 456_000_000
    script.pnlHistory?.returnBps = 410
    script.friendsBoard = ProfileSampleFriends.board
    script.homeCabals = [
        ProfileSampleCabals.cabal(.sampleACCapital, role: "creator"),
        ProfileSampleCabals.cabal(.sampleTechTitans),
        ProfileSampleCabals.cabal(.sampleDegens),
    ]
    script.portfolio = .sampleOwnProfile
    script.invites = [ProfileSampleCabals.quantKidsInvite]
    script.followers = ProfileSampleFriends.followers
    script.following = .init(items: Array(ProfileSampleFriends.followers.items.prefix(2)), nextCursor: nil)
    switch scenario {
    case .loss:
        let rising = script.pnlHistory?.points ?? []
        script.pnlHistory?.points = zip(rising, rising.reversed()).map { point, mirror in
            .init(
                at: point.at, equityMicros: mirror.equityMicros,
                pnlMicros: mirror.equityMicros - (rising.last?.equityMicros ?? 0))
        }
        script.pnlHistory?.pnlMicros = -212_400_000
        script.pnlHistory?.returnBps = -190
    case .empty, .tabsEmpty, .raceAlone:
        script.homeCabals = []
        script.invites = []
        script.friendsBoard = ProfileSampleFriends.alone
        script.userActivity = .sampleEmpty
        if scenario == .empty {
            script.portfolio = nil
            script.pnlHistory = nil
        }
    case .tabsUnvalued:
        script.homeCabals = [
            ProfileSampleCabals.cabal(.sampleACCapital), ProfileSampleCabals.cabal(.sampleQuantKids),
        ]
        script.portfolio = .sampleWithUnfunded
    case .tabsStale:
        script.portfolio?.cabals[1].stale = true
        script.portfolio?.cabals[1].valuedAt = Date.now.addingTimeInterval(-3 * 86_400)
    case .tabsSettling:
        script.portfolio?.cabals[1].valueMicros = 0
        script.portfolio?.cabals[1].returnBps = nil
        script.portfolio?.cabals[1].arrivingMicros = 100_000_000
    case .tabsError:
        script.failingPaths = [
            "/me/cabals": 503, "/activity": 503, "/me/pnl-history": 503, "/leaderboards/people": 503,
        ]
    case .raceError: script.failingPaths = ["/leaderboards/people": 503]
    case .followersEmpty: script.followers = .sampleEmpty
    case .followersError: script.failingPaths = ["/followers": 503]
    default:
        if scenario.routes.first is UserProfileRoute { fillPerson(&script, for: scenario) }
    }
    return script
}

private func fillPerson(_ script: inout SampleAPIScript, for scenario: ProfileSampleScenario) {
    guard scenario != .personViewer else { return }
    script.user = .sample
    script.user.displayName = "Mia"
    script.user.handle = "mia"
    script.user.photoUrl = nil
    script.user.bio = "Ads, chips, and patience."
    script.user.followerCount = 241
    script.user.followingCount = 36
    script.user.pnl1mMicros = 4_210_000_000
    script.user.return1mBps = 2_100
    script.userActivity = .sampleChristelle
    switch scenario {
    case .personFollowing: script.user.followedByMe = true
    case .personPrivate:
        script.user.returnPrivate = true
        script.userCabals = .sampleHiddenPerformance
    case .personNotFound: script.failingPaths = ["/users/sample-mia": 404]
    case .personError: script.failingPaths = ["/users/sample-mia": 503]
    case .personChristelleActivity, .personChristelleCabals: script.user = .sampleLeader
    case .personUnranked:
        script.user = .sampleUnranked
        script.userCabals = .init(cabals: [])
    case .personBlocked: script.user.blockedByMe = true
    default: break
    }
}

private enum ProfileSampleFriends {
    private static let viewer = Components.Schemas.LeaderboardRow.sample(
        rank: 8, id: "sample-user", name: "Logan", pnlMicros: 456_000_000, returnBps: 410)

    static let alone = page([row(1, "Logan", 456, 410, id: "sample-user")])
    static let board = page([
        row(1, "Mia", 4_210, 2_100), row(2, "Leo", 3_180, 1_840), row(3, "Christelle", 2_410, 1_240),
        row(4, "Kai Cenat", 1_960, 1_110), row(5, "Noah Park", 1_204, 930), row(6, "Zoe Ruiz", 890, 640),
        row(7, "Sam", 512, 480), row(8, "Logan", 456, 410, id: "sample-user"), row(9, "Andres", 0, 0),
        row(10, "Nora", -145, -160),
    ])

    private static func page(_ rows: [Components.Schemas.LeaderboardRow]) -> Components.Schemas.LeaderboardPage {
        var page = Components.Schemas.LeaderboardPage.samplePeople(range: ._1m, count: 0, me: viewer)
        page.rows = rows
        if let mine = rows.first(where: { $0.subject.id == "sample-user" }) { page.me?.rank = mine.rank }
        return page
    }

    private static func row(
        _ rank: Int32, _ name: String, _ dollars: Int64, _ bps: Int64, id: String? = nil
    ) -> Components.Schemas.LeaderboardRow {
        .sample(
            rank: rank, id: id ?? "sample-\(name.lowercased().prefix(4))", name: name,
            pnlMicros: dollars * 1_000_000, returnBps: bps)
    }

    static let followers = Components.Schemas.FollowsPage(
        items: [
            person("leo", "Leo", followed: true), person("logan", "Logan", id: "sample-user"),
            person("nora", "Nora", followed: false), person("sam", "Sam", followed: true),
            person("zoe", "Zoe Ruiz", followed: false),
        ], nextCursor: nil)

    private static func person(
        _ handle: String, _ name: String, id: String? = nil, followed: Bool = false
    ) -> Components.Schemas.FollowUser {
        .init(
            userId: id ?? "sample-\(handle)", handle: handle, displayName: name, photoUrl: nil, followedByMe: followed)
    }
}

private func apiMode(for scenario: ProfileSampleScenario) -> SampleAPIScript.Mode {
    switch scenario {
    case .empty: .empty
    case .loading, .raceLoading, .followersLoading, .personLoading: .hang
    case .error, .failed: .offline
    default: .populated
    }
}

final class ProfileSampleHarnessEntry: SampleHarnessEntry {
    @MainActor
    override class func root(arguments: [String], auth: PrivyAuthService) -> AnyView? {
        return scenarioRoot(
            ProfileSampleScenario.self, flag: "-MonacoProfileSample", arguments: arguments
        ) { scenario in
            SampleAPIProtocol.install(apiScript(for: scenario))
            return AnyView(ProfileSampleHarness(scenario: scenario, auth: auth))
        }
    }
}
#endif
