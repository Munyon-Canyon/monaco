import MonacoAPI
import MonacoCore
import SwiftUI

enum CabalEmptySlot: CabalSection {
    static let isLive = true

    static func body(for context: CabalContext) -> some View {
        CabalSetupSteps(cabalID: context.cabalID)
    }
}

struct CabalSetupReader<Content: View>: View {
    @ViewBuilder let content: (CabalSetup?) -> Content

    @Environment(\.cabalModel) private var cabalModel
    @Environment(\.cabalPotModel) private var potModel
    @Environment(\.cabalEmptyModel) private var emptyModel

    var body: some View {
        content(
            CabalSetup(
                cabal: cabalModel?.cabal, hasClosedProposal: emptyModel?.hasClosedProposal,
                potState: potModel?.summary?.state))
    }
}

extension CabalSetup {
    static func isBare(_ setup: CabalSetup?) -> Bool { setup.map { !$0.hasMoney } ?? false }
}

struct CabalSetupSteps: View {
    let cabalID: String

    @Environment(AppEnvironment.self) private var environment
    @Environment(\.hostMainTab) private var hostMainTab
    @Environment(\.cabalModel) private var cabalModel
    @State private var showsInvite = false

    var body: some View {
        CabalSetupReader { setup in
            if let setup, let cabal = cabalModel?.cabal {
                MonacoStepList(
                    steps: CabalSetupStep.allCases, done: setup.done, current: setup.current, title: \.title
                ) { step in
                    action(step, cabal: cabal)
                }
                .padding(.horizontal, MonacoTheme.Space.gutter)
                .accessibilityElement(children: .contain)
                .accessibilityIdentifier("cabal-setup")
                .sheet(isPresented: $showsInvite) { CabalInviteSheet(cabal: cabal) }
            } else {
                Color.clear.frame(height: 0)
            }
        }
    }

    @ViewBuilder private func action(_ step: CabalSetupStep, cabal: Components.Schemas.Cabal) -> some View {
        switch step {
        case .start:
            EmptyView()
        case .invite:
            Button("Invite") { showsInvite = true }
                .buttonStyle(.monacoCompactProminent)
                .accessibilityIdentifier("cabal-empty-invite")
        case .fund:
            Button("Fund") { open(FundRoute(cabalID: cabalID, cabalName: cabal.name)) }
                .buttonStyle(.monacoCompactProminent)
                .accessibilityIdentifier("cabal-empty-fund")
        case .propose:
            if cabal.me?.canPropose == true {
                Button("Propose") { open(ProposeRoute(cabalID: cabalID, start: .buy)) }
                    .buttonStyle(.monacoCompactProminent)
                    .accessibilityIdentifier("cabal-empty-propose")
            }
        }
    }

    private func open(_ route: any AppRoute) {
        environment.navigator.open(route, in: hostMainTab ?? environment.navigator.selectedTab)
    }
}
