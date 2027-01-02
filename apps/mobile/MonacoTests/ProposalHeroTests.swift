import MonacoAPI
import MonacoCore
import SwiftUI
import Testing
import UIKit

@testable import Monaco

@MainActor
struct ProposalHeroTests {
    private nonisolated static let now = Date(timeIntervalSince1970: 1_792_662_780)
    private static var utc: Calendar {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC") ?? .current
        return calendar
    }

    private static func model(_ fixture: Components.Schemas.ProposalDetail) -> ProposalDetailModel {
        let api = APIClient(
            serverURL: testServerURL, tokens: StubTokenProvider(token: "token"),
            transport: StubTransport(.failure(URLError(.notConnectedToInternet))))
        return ProposalDetailModel(
            sample: fixture, members: [], asset: .nvda, repository: ProposalsRepository(api: api),
            hints: FakeHintSource(), now: { now }, calendar: utc)
    }

    private static let spoken = "About 1.82 shares at $220.00. 2 percent of treasury."

    @Test func theOpenHeroReadsItsFactsAsOneLineAtEverySize() async throws {
        let model = Self.model(.openNVDA(now: Self.now))
        let detail = try #require(model.value)
        let summary = try #require(model.summary)
        let facts = ProposalFacts.make(detail: detail, asset: model.asset)
        #expect(facts?.spoken == Self.spoken)
        for size in [DynamicTypeSize.large, .accessibility3] {
            let hero = NavigationStack {
                ProposalHero(model: model, summary: summary, facts: facts, paused: false)
            }
            let expected = "Buy NVDA, $400. " + Self.spoken
            let labels = try await RenderedView.labels(hero, size: size) { $0.contains(expected) }
            #expect(labels.contains(expected), "\(size): \(labels)")
        }
    }

    @Test func aFilledProposalHasNoEstimateToExplain() throws {
        let model = Self.model(.filledNVDA(now: Self.now))
        let detail = try #require(model.value)
        #expect(ProposalFacts.make(detail: detail, asset: model.asset) == nil)
    }

    @Test func theInfoLabelNamesWhatTheSheetExplains() {
        #expect(ProposalHero.infoLabel(.price) == "About price")
        #expect(ProposalHero.infoLabel(.estimate) == "About the estimate")
    }

    @Test func theProposerFirstNameIsTheFirstWordOrNil() {
        #expect(ProposalHero.firstName(of: "Mia Chen") == "Mia")
        #expect(ProposalHero.firstName(of: "Mia") == "Mia")
        #expect(ProposalHero.firstName(of: "  Mia   Chen ") == "Mia")
        #expect(ProposalHero.firstName(of: "  ") == nil)
        #expect(ProposalHero.firstName(of: nil) == nil)
    }

    @Test func theProposerGroupReadsRelativeThenDated() {
        let recent = ProposalHero.proposedLabel(
            firstName: "Mia", createdAt: Self.now.addingTimeInterval(-7_200), now: Self.now, calendar: Self.utc)
        #expect(recent == "Mia proposed this 2 hours ago")
        let minutes = ProposalHero.proposedLabel(
            firstName: "Mia", createdAt: Self.now.addingTimeInterval(-60), now: Self.now, calendar: Self.utc)
        #expect(minutes == "Mia proposed this 1 minute ago")
        let old = ProposalHero.proposedLabel(
            firstName: "Mia", createdAt: Self.now.addingTimeInterval(-86_400 * 3), now: Self.now, calendar: Self.utc)
        #expect(old == "Mia proposed this on Oct 19")
    }

    @Test func theHeroAmountDropsWholeDollarCents() {
        #expect(ProposalHero.amountLabel(micros: 400_000_000) == "$400")
        #expect(ProposalHero.amountLabel(micros: 900_000_000) == "$900")
        #expect(ProposalHero.amountLabel(micros: 12_500_000) == "$12.50")
    }
}
