import MonacoCore
import SwiftUI

struct ProposalPassedMoment: Equatable, Identifiable {
    let proposalID: String
    var id: String { proposalID }
    let title: String
    let trade: String
    let yesCount: Int
    let yesVoters: [ProposalSides.Entry]
}

extension ProposalPassedMoment {
    @MainActor
    init?(detail: ProposalDetail, model: ProposalDetailModel, viewerID: String?) {
        let summary = detail.summary
        guard let trade = ProposalResultCopy.momentTrade(summary.swap) else { return nil }
        proposalID = summary.id
        title = ProposalResultCopy.momentTitle(
            symbol: summary.symbol, assetKind: model.asset?.kind ?? .stock, isSell: summary.kind == "sell")
        self.trade = trade
        yesCount = summary.tally.yes
        yesVoters = model.sides(viewerID: viewerID)?.yes ?? []
    }
}

struct ProposalPassedSheet: View {
    let moment: ProposalPassedMoment
    let onSeeCabal: () -> Void

    @Environment(\.dismiss) private var dismiss
    @ScaledMetric(relativeTo: .largeTitle) private var checkSize: CGFloat = 44

    private static let dome: CGFloat = 104
    private static let face: CGFloat = 44
    private static let titleTracking: CGFloat = -2.6

    var body: some View {
        ViewThatFits(in: .vertical) {
            content.frame(maxHeight: .infinity)
            ScrollView { content.padding(.vertical, MonacoTheme.Space.xl) }
        }
        .frame(maxWidth: .infinity)
        .safeAreaInset(edge: .top, alignment: .trailing) {
            MonacoGlassButton(icon: .close, accessibilityLabel: "Close", style: .glass, placement: .content) {
                dismiss()
            }
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .accessibilityIdentifier("proposal-passed-close")
        }
        .safeAreaInset(edge: .bottom) {
            Button("See the cabal") {
                dismiss()
                onSeeCabal()
            }
            .buttonStyle(.monacoPrimary)
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .padding(.bottom, MonacoTheme.Space.s)
            .accessibilityIdentifier("proposal-passed-cabal")
        }
        .background { MonacoMomentBackdrop() }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("proposal-passed-sheet")
        .onAppear { Haptics.success() }
    }

    private var content: some View {
        VStack(spacing: MonacoTheme.Space.root) {
            MonacoDome(size: Self.dome, isGo: true) {
                Image(monaco: .check).font(.monaco(fixed: min(checkSize, Self.dome / 2)).weight(.semibold))
            }
            .accessibilityHidden(true)
            Text(moment.title)
                .font(MonacoTheme.Typo.moment)
                .tracking(Self.titleTracking)
                .minimumScaleFactor(0.5)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityAddTraits(.isHeader)
                .accessibilityIdentifier("proposal-passed-title")
            Text(moment.trade)
                .font(MonacoTheme.Typo.title)
                .fixedSize(horizontal: false, vertical: true)
                .monacoPrivateFigure()
                .accessibilityIdentifier("proposal-passed-trade")
            if !moment.yesVoters.isEmpty {
                MonacoFaceStack(
                    members: moment.yesVoters.map {
                        .init(id: $0.id, displayName: $0.name, photoURL: $0.photoURL?.absoluteString)
                    }, size: Self.face, maxFaces: 5)
            }
            Text(ProposalResultCopy.momentVotes(yes: moment.yesCount))
                .font(MonacoTheme.Typo.body)
                .accessibilityIdentifier("proposal-passed-tally")
        }
        .foregroundStyle(MonacoTheme.primaryText)
        .multilineTextAlignment(.center)
        .padding(.horizontal, MonacoTheme.Space.gutter)
    }
}
