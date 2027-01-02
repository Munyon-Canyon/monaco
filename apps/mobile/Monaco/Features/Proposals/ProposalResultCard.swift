import MonacoCore
import SwiftUI

struct ProposalResultCard<Action: View>: View {
    let status: ProposalStatus
    let tally: ProposalTally
    let caption: String?
    let accessibilitySummary: String
    var sides: ProposalSides?
    @ViewBuilder var action: () -> Action
    @Environment(\.proposalDetail) private var model
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var showsVotes = false

    private static var face: CGFloat { 28 }
    private static var faceGap: CGFloat { 6 }

    private var showsVotesColumns: Bool { status != .withdrawn && status != .voided }

    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
            ViewThatFits(in: .horizontal) {
                HStack(spacing: MonacoTheme.Space.s) {
                    outcome
                    Spacer(minLength: MonacoTheme.Space.s)
                    action()
                }
                VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
                    outcome
                    action()
                }
            }
            if showsVotesColumns {
                Button {
                    showsVotes = true
                } label: {
                    columns.contentShape(Rectangle())
                }
                .buttonStyle(.monacoPlain)
                .accessibilityLabel(ProposalResultCopy.tallyLine(tally: tally))
                .accessibilityHint("Shows who voted")
                .accessibilityIdentifier("proposal-result-tally")
                if let sides {
                    Color.clear
                        .frame(height: 1)
                        .accessibilityElement()
                        .accessibilityLabel(Self.spokenSides(sides))
                        .accessibilityIdentifier("proposal-sides")
                }
            }
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(accessibilitySummary)
        .accessibilityIdentifier("proposal-result")
        .sheet(isPresented: $showsVotes) { ProposalVotesSheet(model: model) }
    }

    static func spokenSides(_ sides: ProposalSides) -> String {
        [ProposalSides.Side.yes, .no, .notVoted].filter { !sides.line(for: $0).isEmpty }
            .map { sides.spokenLine(for: $0) }.joined(separator: ". ")
    }

    private var outcome: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
            Text(ProposalResultCopy.headline(status: status))
                .font(MonacoTheme.Typo.section)
                .foregroundStyle(MonacoTheme.primaryText)
                .accessibilityAddTraits(.isHeader)
            if let caption {
                Text(caption)
                    .font(MonacoTheme.Typo.subhead)
                    .foregroundStyle(MonacoTheme.secondaryText)
                    .accessibilityIdentifier("proposal-result-caption")
            }
        }
    }

    @ViewBuilder private var columns: some View {
        if dynamicTypeSize.isAccessibilitySize {
            VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
                column("Yes", tally.yes, sides?.yes)
                column("No", tally.no, sides?.no)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        } else {
            HStack(alignment: .top, spacing: MonacoTheme.Space.m) {
                column("Yes", tally.yes, sides?.yes)
                column("No", tally.no, sides?.no)
                    .padding(.leading, MonacoTheme.Space.m)
                    .overlay(alignment: .leading) { Rectangle().fill(MonacoTheme.border).frame(width: 1) }
            }
            .fixedSize(horizontal: false, vertical: true)
        }
    }

    private func column(_ title: String, _ count: Int, _ voters: [ProposalSides.Entry]?) -> some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
            HStack(alignment: .firstTextBaseline, spacing: MonacoTheme.Space.xs) {
                Text("\(count)").font(MonacoTheme.Typo.count)
                Text(title).font(MonacoTheme.Typo.headline)
            }
            .foregroundStyle(MonacoTheme.primaryText)
            if let voters, !voters.isEmpty {
                ReactionFlowLayout(spacing: Self.faceGap) {
                    ForEach(voters) { voter in
                        MonacoAvatar(
                            photoURL: voter.photoURL?.absoluteString, displayName: voter.name, size: Self.face,
                            seed: voter.id)
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }
}
