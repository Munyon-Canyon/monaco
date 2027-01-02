#if DEBUG
import MonacoAPI
import MonacoCore
import SwiftUI

/// Debug-only sample data for the Cabals tab. Launch with
/// `-MonacoCabalsTabSample` to open the tab without sign-in or a backend
/// (screenshots and XCUITests). Never compiled into Release builds.
enum CabalsTabSampleData {
    static let launchArgument = "-MonacoCabalsTabSample"
    static let scenarioArgument = "-MonacoCabalsTabSampleScenario"

    /// What the tab is booted into. Add a scenario rather than a second harness:
    /// the point of this file is that every Cabals screenshot comes from the
    /// same fixed cabals.
    enum Scenario: String {
        /// Signed in, cabals loaded. The default.
        case normal
        /// The cabals list failed to read. It offers a retry and does not claim the
        /// member has no cabals.
        case cabalsUnavailable
        /// No read has answered yet, so the list shows its placeholders.
        case cabalsLoading
        case empty
        case fReady
        case fFew
        case fUnfunded
        case fMenu
        case fAdd
    }

    static func matches(_ arguments: [String]) -> Bool {
        arguments.contains(launchArgument)
    }

    static var scenario: Scenario {
        let arguments = ProcessInfo.processInfo.arguments
        guard let flag = arguments.firstIndex(of: scenarioArgument),
            arguments.indices.contains(flag + 1),
            let scenario = Scenario(rawValue: arguments[flag + 1])
        else { return .normal }
        return scenario
    }

    @MainActor
    static var script: SampleAPIScript {
        switch scenario {
        case .normal: SampleAPIScript()
        case .cabalsUnavailable: SampleAPIScript(mode: .cabalsUnavailable)
        case .cabalsLoading: SampleAPIScript(mode: .hang)
        case .empty: emptyScript
        case .fReady, .fMenu, .fAdd: fReadyScript
        case .fFew: fFewScript
        case .fUnfunded: fUnfundedScript
        }
    }

    @MainActor
    private static var fReadyScript: SampleAPIScript {
        var script = HomeSampleData.script(.loss, proposals: [.fVote])
        script.portfolio = .sampleOwnProfile
        script.pendingVotes = script.pendingVotes.map { vote in
            var moved = vote
            moved.cabalId = Components.Schemas.CabalRef.sampleACCapital.id
            moved.cabalName = Components.Schemas.CabalRef.sampleACCapital.name
            return moved
        }
        script.invites = [quantKidsInvite]
        script.cabalBoard = topCabals
        return script
    }

    @MainActor
    private static var fFewScript: SampleAPIScript {
        var script = HomeSampleData.script(.loss, proposals: [])
        script.portfolio = .sampleFewCabals
        script.invites = []
        script.pendingVotes = []
        script.cabalBoard = topCabals
        return script
    }

    private static let topCabals: [Components.Schemas.LeaderboardRow] = [
        topRow(1, "Long Game", pnl: 6_240_000_000, bps: 1_820),
        topRow(2, "Night Owls", pnl: 3_905_000_000, bps: 1_240),
        topRow(3, "Dip Buyers", pnl: 2_180_000_000, bps: 960),
    ]

    private static func topRow(_ rank: Int32, _ name: String, pnl: Int64, bps: Int64)
        -> Components.Schemas.LeaderboardRow
    {
        .sample(
            rank: rank, id: "00000000-0000-7000-8000-0000000003\(String(format: "%02d", rank))", name: name,
            kind: .cabal, valueMicros: pnl * 4, pnlMicros: pnl, returnBps: bps)
    }

    @MainActor
    private static var fUnfundedScript: SampleAPIScript {
        var script = HomeSampleData.script(.loss, proposals: [])
        var portfolio = Components.Schemas.MyPortfolio.sampleLoss
        portfolio.cabals = Array(portfolio.cabals.suffix(1))
        script.portfolio = portfolio
        return script
    }

    private static var quantKidsInvite: Components.Schemas.CabalInvite {
        var invite = Components.Schemas.CabalInvite.sample
        invite.cabal = Components.Schemas.CabalInviteCabal(
            id: Components.Schemas.CabalRef.sampleQuantKids.id, name: Components.Schemas.CabalRef.sampleQuantKids.name,
            pictureUrl: nil, memberCount: 5)
        return invite
    }

    @MainActor
    private static var emptyScript: SampleAPIScript {
        var script = HomeSampleData.script(.empty, proposals: [])
        script.mode = .empty
        return script
    }

    nonisolated static let createdCabalID = "5b1f0c9e-0007-4c55-9a51-000000000007"

    /// A stubbed create that always succeeds.
    @MainActor
    struct Actions: CabalsActionSource {
        func createCabal(_ input: CreateCabalInput, submission: IdempotentSubmission) async throws
            -> Components.Schemas.Cabal
        {
            try await Task.sleep(for: .milliseconds(120))
            var created = Components.Schemas.Cabal.sample(role: "creator")
            created.id = createdCabalID
            created.name = input.name
            return created
        }
    }
}

struct CabalsTabSampleHarness: View {
    @ObservedObject var auth: PrivyAuthService

    var body: some View {
        SampleAppFrame(
            auth: auth, tab: .cabals,
            session: CabalsTabSampleData.scenario == .cabalsLoading ? SampleAppFrame.loading : SampleAppFrame.signedIn)
    }
}

final class CabalsTabSampleHarnessEntry: SampleHarnessEntry {
    @MainActor
    override class func root(arguments: [String], auth: PrivyAuthService) -> AnyView? {
        guard CabalsTabSampleData.matches(arguments) else { return nil }
        SampleAPIProtocol.install(CabalsTabSampleData.script)
        return AnyView(CabalsTabSampleHarness(auth: auth))
    }
}

final class JoinCabalSampleHarnessEntry: SampleHarnessEntry {
    static let launchArgument = "-MonacoJoinCabalSample"

    @MainActor
    override class func root(arguments: [String], auth: PrivyAuthService) -> AnyView? {
        guard let flag = arguments.firstIndex(of: launchArgument) else { return nil }
        let state = arguments.indices.contains(flag + 1) ? arguments[flag + 1] : "empty"
        SampleAPIProtocol.install(CabalsTabSampleData.script)
        return AnyView(
            SampleAppFrame(auth: auth, tab: .cabals, routes: [JoinCabalSampleRoute(isRefused: state == "refused")]))
    }
}

nonisolated private struct JoinCabalSampleRoute: AppRoute {
    let isRefused: Bool

    @MainActor func destination() -> some View {
        JoinCabalView(link: isRefused ? "example.com/hello" : "", isRefused: isRefused)
    }
}

final class CreateCabalSampleHarnessEntry: SampleHarnessEntry {
    static let launchArgument = "-MonacoCreateCabalSample"

    @MainActor
    override class func root(arguments: [String], auth _: PrivyAuthService) -> AnyView? {
        guard let flag = arguments.firstIndex(of: launchArgument) else { return nil }
        let state = arguments.indices.contains(flag + 1) ? arguments[flag + 1] : "ready"
        let tooLong = String(repeating: "Sunday ", count: 6)
        let form: CreateCabalForm
        switch state {
        case "invalid": form = CreateCabalForm(name: tooLong)
        case "selectedVoters": form = CreateCabalForm(name: "Sunday Investors", voterMode: .picked)
        default: form = CreateCabalForm(name: "Sunday Investors", joinPolicy: .request, expiry: .oneDay)
        }
        return AnyView(
            NavigationStack {
                CreateGroupView(
                    actions: CabalsTabSampleData.Actions(), form: form, isCreating: state == "creating",
                    submitFailed: state == "error", autofocus: false)
            }
        )
    }
}
#endif
