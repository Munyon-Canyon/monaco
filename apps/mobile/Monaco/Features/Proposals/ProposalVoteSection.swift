import MonacoAnalytics
import MonacoCore
import SwiftUI

struct ProposalVoteSection: View {
    enum Card: Equatable {
        case hidden
        case readOnly
        case pair
        case voted(ProposalBallot)
    }

    private static let gap: CGFloat = 10

    let model: ProposalDetailModel
    let summary: ProposalSummary
    var haptics: VoteHaptics = .live
    var warning: @MainActor () -> Void = Haptics.warning
    var viewerID: String?
    var comments: CommentsModel?
    var castVote: Binding<CastVote?> = .constant(nil)
    @Environment(ToastCenter.self) private var toasts
    @Environment(AppEnvironment.self) private var environment: AppEnvironment?
    @Environment(\.analytics) private var analytics
    @State private var holding = false
    @State private var showsVotes = false

    private var state: ProposalState { summary.state(now: .now) }
    private var viewer: String? { viewerID ?? environment?.viewer?.userID }
    private var role: ProposalViewerRole { model.viewerRole(viewerID: viewer) }
    private var isSettled: Bool { model.lastVote?.settled == true }

    static func card(
        isOpen: Bool, isSettled: Bool, role: ProposalViewerRole, selection: ProposalVoteSelection
    ) -> Card {
        if isSettled { return .pair }
        guard isOpen else { return .hidden }
        guard role == .voter else { return .readOnly }
        if case .committed(let side) = selection { return .voted(side) }
        return .pair
    }

    private var card: Card {
        Self.card(isOpen: state.isOpen, isSettled: isSettled, role: role, selection: model.voteSelection)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: Self.gap) {
            switch card {
            case .hidden: EmptyView()
            case .readOnly: readOnly
            case .pair: pair
            case .voted(let side): voted(side)
            }
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .onChange(of: model.voteSelection) { old, new in
            if VoteHaptics.playsLanded(from: Self.selection(old), to: Self.selection(new)) { haptics.landed() }
        }
        .sheet(isPresented: $showsVotes) { ProposalVotesSheet(model: model) }
    }

    private var tally: ProposalTally { summary.tally }
    private var shown: ProposalTally? { summary.shownTally }
    private var bar: VoteTallyBar { VoteTallyBar(yes: shown?.yes, no: shown?.no, eligible: tally.voters) }

    private var selection: Binding<VoteSelection> {
        Binding(
            get: { Self.selection(model.voteSelection) },
            set: { model.voteSelection = Self.selection($0) })
    }

    static func selection(_ value: ProposalVoteSelection) -> VoteSelection {
        switch value {
        case .none: .none
        case .picked(let side): .picked(side.voteSide)
        case .pending(let side): .pending(side.voteSide)
        case .committed(let side): .committed(side.voteSide)
        }
    }

    static func selection(_ value: VoteSelection) -> ProposalVoteSelection {
        switch value {
        case .none: .none
        case .picked(let side): .picked(side.ballot)
        case .pending(let side): .pending(side.ballot)
        case .committed(let side): .committed(side.ballot)
        }
    }

    private func footer(@ViewBuilder trailing: () -> some View) -> some View {
        let trailing = trailing()
        return ViewThatFits(in: .horizontal) {
            HStack(spacing: MonacoTheme.Space.s) {
                statusLine
                trailing
            }
            VStack(alignment: .leading, spacing: 0) {
                statusLine
                trailing
            }
        }
    }

    @ViewBuilder private var statusLine: some View {
        if case .picked = model.voteSelection {
            hint
        } else {
            Button {
                showsVotes = true
            } label: {
                VoteStatusLine(
                    result: nil,
                    facts: [ProposalVoteCopy.turnoutLine(tally: tally, expiresAt: summary.expiresAt, now: .now)],
                    identifierPrefix: "proposal")
            }
            .buttonStyle(.monacoPlain)
            .accessibilityHint("Shows who voted")
        }
    }

    private var readOnly: some View {
        let middle =
            role == .memberNotVoter
            ? ProposalVoteCopy.readOnlyVoterLabel(cabalName: summary.cabalName)
            : ProposalVoteCopy.readOnlyLabel(cabalName: summary.cabalName)
        return VStack(alignment: .leading, spacing: 0) {
            bar
            footer {
                Text(middle)
                    .font(MonacoTheme.Typo.subhead)
                    .foregroundStyle(MonacoTheme.secondaryText)
            }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(ProposalVoteCopy.readOnlyAccessibilityLabel(tally: tally, middle: middle))
        .accessibilityIdentifier("proposal-vote-readonly")
    }

    private var pair: some View {
        VStack(alignment: .leading, spacing: Self.gap) {
            bar
            VotePair(
                yes: shown?.yes, no: shown?.no, selection: selection, isEnabled: !isSettled,
                identifierPrefix: "proposal", onCommit: commit, onPhaseChange: { holding = $0 == .holding },
                haptics: VoteHaptics(pick: haptics.pick, landed: {}))
            if let facts = model.settledFacts {
                settled(facts)
            } else {
                footer { remindControl }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("proposal-vote")
    }

    @ViewBuilder private func settled(_ facts: [String]) -> some View {
        VoteStatusLine(result: settledMark, facts: facts, identifierPrefix: "proposal")
            .accessibilityIdentifier("proposal-vote-settled")
        if let deciding = model.decidingLine {
            Text(deciding)
                .font(MonacoTheme.Typo.subhead)
                .foregroundStyle(MonacoTheme.secondaryText)
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
                .accessibilityIdentifier("proposal-vote-deciding")
        }
    }

    private var settledMark: VoteResultMark {
        guard model.lastVote?.status == .passed else { return .failed }
        return summary.status == .executed || summary.isRule ? .passed : .executing
    }

    private var hint: some View {
        Label(
            ProposalVoteCopy.hint(holding ? .holding : .picked), systemImage: holding ? "hand.tap" : "hand.point.up"
        )
        .font(MonacoTheme.Typo.subhead)
        .foregroundStyle(MonacoTheme.secondaryText)
        .frame(maxWidth: .infinity, minHeight: MonacoButtonMetrics.hitTarget, alignment: .leading)
        .accessibilityIdentifier("proposal-vote-hint")
    }

    private func voted(_ side: ProposalBallot) -> some View {
        let line = ProposalVoteCopy.committedOrdinary(choice: side, tally: tally)
        return VStack(alignment: .leading, spacing: Self.gap) {
            bar
            VoteHoldRow(
                yes: VoteHoldButton(side: .yes, count: shown?.yes, phase: side == .yes ? .committed : .dimmed),
                no: VoteHoldButton(side: .no, count: shown?.no, phase: side == .no ? .committed : .dimmed)
            )
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(line.accessibilityLabel)
            .accessibilityIdentifier("proposal-voted")
            footer {
                Button("Change") { model.beginChange() }
                    .buttonStyle(.monacoText)
                    .accessibilityIdentifier("proposal-change-vote")
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("proposal-vote")
    }

    private func commit(_ side: VoteSide) {
        Task {
            if await model.vote(side.ballot.rawValue) {
                accepted()
            } else {
                refused()
            }
        }
    }

    private func accepted() {
        analytics.step(.vote(.voteCast))
        guard let outcome = model.lastVote else { return }
        let toast = ProposalVoteCopy.toast(outcome: outcome)
        let action =
            toast.offersUndo
            ? MonacoToastAction(title: "Undo", expiresAt: outcome.undoUntil) { undo() }
            : nil
        let sample = PushSample.afterVote(
            symbol: summary.symbol, status: outcome.status, tally: outcome.tally, isSell: summary.kind == "sell",
            usdcMicros: summary.usdcMicros, closesAt: summary.expiresAt, swap: summary.swap, pendingUnits: nil,
            isRule: summary.isRule,
            callerName: HomePendingVote.callerName(
                proposerID: summary.proposerID, name: model.members.first { $0.id == summary.proposerID }?.name,
                viewerID: viewer))
        let announce = {
            toasts.show(vote: toast, action: action)
            guard let prompt = environment?.pushPrePrompt else { return }
            Task { await prompt.noteFirstVote(sample: sample, after: toasts) }
        }
        if comments?.canComment == true, !outcome.settled, !outcome.changed {
            castVote.wrappedValue = CastVote(side: outcome.choice, announce: announce)
        } else {
            announce()
        }
    }

    private func refused() {
        warning()
        if let message = model.voteRefusal?.message ?? model.errorMessage {
            toasts.current = MonacoToast(message: message)
        }
    }

    private func undo() {
        Task {
            if await model.undo() {
                analytics.step(.vote(.voteUndone))
                toasts.show(success: ProposalVoteCopy.undone)
            } else if let message = model.undoRefusal?.message ?? model.errorMessage {
                toasts.current = MonacoToast(message: message)
            }
        }
    }
}

extension ProposalVoteSection {
    @ViewBuilder private var remindControl: some View {
        if let remind = model.remind, state.isOpen, role == .voter, summary.myBallot == nil {
            RemindControl(isOn: remind.isOn, offTitle: "Remind me", onTitle: "Reminder on") { toggleRemind(remind) }
                .disabled(remind.isSending)
                .accessibilityLabel(remind.isOn ? "Remind me at close, on" : "Remind me at close")
                .accessibilityIdentifier("proposal-remind")
        }
    }

    private func toggleRemind(_ remind: ProposalRemindModel) {
        Task {
            guard let state = await remind.toggle() else {
                if let message = remind.errorMessage { toasts.current = MonacoToast(message: message) }
                return
            }
            toasts.show(
                success: state.isSet
                    ? ProposalRemindModel.toastAfterOn(dueAt: state.dueAt, now: .now) : ProposalRemindModel.offToast)
        }
    }
}

extension ProposalBallot {
    fileprivate var voteSide: VoteSide { self == .yes ? .yes : .no }
}

extension VoteSide {
    fileprivate var ballot: ProposalBallot { self == .yes ? .yes : .no }
}
