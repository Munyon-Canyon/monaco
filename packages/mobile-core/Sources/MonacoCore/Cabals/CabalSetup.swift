import Foundation
import MonacoAPI
import Observation

public enum CabalSetupStep: Int, CaseIterable, Sendable {
    case start, invite, fund, propose

    public var title: String {
        switch self {
        case .start: "Start a cabal"
        case .invite: "Invite friends"
        case .fund: "Put money in"
        case .propose: "Propose a stock"
        }
    }
}

public struct CabalSetup: Equatable, Sendable {
    public let done: Set<CabalSetupStep>
    public let isAlone: Bool

    public init?(
        cabal: Components.Schemas.Cabal?, hasClosedProposal: Bool?, potState: CabalPotSummary.PotState?
    ) {
        guard let cabal, cabal.me != nil, !CabalClosedModel.isReadOnly(cabal.status), cabal.openProposalCount == 0,
            hasClosedProposal == false, let potState
        else { return nil }
        isAlone = cabal.memberCount <= 1
        var done: Set<CabalSetupStep> = [.start]
        if !isAlone { done.insert(.invite) }
        if potState != .zero { done.insert(.fund) }
        self.done = done
    }

    public var hasMoney: Bool { done.contains(.fund) }

    public var current: CabalSetupStep? { CabalSetupStep.allCases.first { !done.contains($0) } }
}

@Observable
@MainActor
public final class CabalEmptyModel {
    public private(set) var hasClosedProposal: Bool?
    public private(set) var isSettled = false

    private let cabalID: String
    private let api: APIClient
    private let hints: any HintSource
    @ObservationIgnored private lazy var refresher = HintRefresher { [weak self] in await self?.load() }

    public init(cabalID: String, api: APIClient, hints: any HintSource) {
        self.cabalID = cabalID
        self.api = api
        self.hints = hints
    }

    public func load() async {
        let cabalID = cabalID
        defer { isSettled = true }
        guard
            let page = try? await api.read({ client in
                try await client.getCabalProposals(path: .init(id: cabalID), query: .init(filter: .closed, limit: 1))
                    .ok.body.json
            })
        else { return }
        hasClosedProposal = !page.proposals.isEmpty
    }

    public func observe() async {
        await refresher.observe([hints.hints(matching: .cabal(id: cabalID, what: nil))])
    }

    public func setVisible(_ visible: Bool) {
        refresher.setVisible(visible)
    }
}
