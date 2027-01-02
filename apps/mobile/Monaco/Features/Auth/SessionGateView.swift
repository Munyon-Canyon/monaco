import MonacoCore
import SwiftUI

/// What the gates say when they can't let the member through. Shared with the sample harness, so
/// a screenshot shows what the app says.
enum SessionGateCopy {
    /// The saved sign-in couldn't be checked (offline). The member is still signed in.
    static let restoreFailedTitle = "You're offline"
    /// Signed in, but the backend session didn't open. Not "Couldn't open Monaco": that is the
    /// generic message set under the title, and the screen used to say it twice.
    static let openFailedTitle = "Your account didn't load"
}

struct SessionGateView: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(AppSessionStore.self) private var session
    @Environment(ToastCenter.self) private var toasts
    @Environment(\.scenePhase) private var scenePhase
    @State private var onboardingCursor = OnboardingCursor.start
    @State private var contactsPromptSeen = true
    @State private var newAccountConfirmed = true
    @State private var pushStepPending = false

    private var debugDetail: String? {
        #if DEBUG
        session.errorDebugDetail
        #else
        nil
        #endif
    }

    var body: some View {
        Group {
            if let profile = session.profile {
                routed(profile)
            } else if let message = session.errorMessage, !session.isLoading {
                SessionFailureView(
                    title: SessionGateCopy.openFailedTitle, message: message,
                    detail: debugDetail,
                    onRetry: {
                        await session.bootstrap(auth: environment.auth, devSession: environment.skipsSessionOpen)
                    },
                    onSignOut: { await environment.signOut() }
                )
                .accessibilityIdentifier("sessionOpenFailedView")
            } else {
                SessionGateSkeleton()
            }
        }
        .task(id: environment.isSignedIn) {
            onboardingCursor = .start
            guard environment.isSignedIn else { return }
            await session.bootstrap(auth: environment.auth, devSession: environment.skipsSessionOpen)
            await attachReferral()
        }
        .onChange(of: environment.settlements.notice) { _, notice in
            guard let notice else { return }
            showSettlement(notice)
        }
        .onChange(of: environment.cashOuts.notice) { _, notice in
            guard let notice else { return }
            toasts.current = MonacoToast(message: notice.message, isSuccess: notice.isSuccess)
        }
        .onChange(of: session.profile?.userID, initial: true) { _, userID in
            contactsPromptSeen = userID.map { FirstRunGate.contactsPromptSeen(userID: $0) } ?? true
            newAccountConfirmed = userID.map { FirstRunGate.newAccountConfirmed(userID: $0) } ?? true
            pushStepPending = userID.map { FirstRunGate.pushStepPending(userID: $0) } ?? false
        }
        .onChange(of: scenePhase) { _, phase in
            guard phase == .active else { return }
            Task { await attachReferral() }
        }
    }

    private func showSettlement(_ notice: SettlementNotice) {
        switch notice.outcome {
        case .fund(let progress):
            guard let line = progress.toast(cabalName: notice.ticket.cabalName) else { return }
            if case .settled = progress {
                Haptics.success()
                toasts.show(success: line)
            } else {
                Haptics.warning()
                toasts.current = MonacoToast(message: line)
            }
        case .withdraw(let progress):
            toasts.current = WithdrawCopy.toast(for: progress, fullBalanceLabel: notice.ticket.fullBalanceLabel).map {
                MonacoToast(
                    message: $0.message, isSuccess: $0.isSuccess,
                    link: $0.link.map { MonacoToastLink(title: $0.title, url: $0.url) })
            }
        }
    }

    private func attachReferral() async {
        guard let userID = session.profile?.userID,
            let result = await environment.referrals.attachPending(userID: userID)
        else { return }
        switch result.outcome {
        case .attached: toasts.show(success: result.toast)
        case .refusedClear: toasts.current = MonacoToast(message: result.toast)
        case .retryLater: break
        }
    }

    private func setPushStepPending(_ isPending: Bool, userID: String) {
        FirstRunGate.setPushStepPending(isPending, userID: userID)
        pushStepPending = isPending
    }

    @ViewBuilder
    private func routed(_ profile: SessionProfile) -> some View {
        let destination = FirstRunGate.destination(
            for: profile, onboardingCursor: onboardingCursor, contactsPromptSeen: contactsPromptSeen,
            connectX: AppFeatures.current.connectX, newAccountConfirmed: newAccountConfirmed,
            pushStepPending: pushStepPending)
        let advance = { onboardingCursor = onboardingCursor.advanced(past: destination) }
        switch destination {
        case .session: SessionGateSkeleton()
        case .newAccount:
            NavigationStack {
                NewAccountStepView(onConfirm: {
                    FirstRunGate.markNewAccountConfirmed(userID: profile.userID)
                    newAccountConfirmed = true
                })
            }
        case .handle:
            NavigationStack {
                HandleStepView(onContinue: {
                    if HandleInput.stepReason(for: profile) == .firstRun {
                        setPushStepPending(true, userID: profile.userID)
                    }
                    advance()
                })
            }
        case .phone: NavigationStack { PhoneStepView(onContinue: advance) }
        case .socials: NavigationStack { SocialsStepView(onContinue: advance) }
        case .findFriends:
            NavigationStack {
                FriendsScreen(onSkip: {
                    FirstRunGate.markContactsPromptSeen(userID: profile.userID)
                    contactsPromptSeen = true
                })
                .navigationDestination(for: AnyAppRoute.self) { $0.destination() }
            }
        case .notifications:
            NavigationStack {
                PushStepView(prompt: environment.pushPrePrompt) {
                    setPushStepPending(false, userID: profile.userID)
                }
            }
        case .restricted(.banned): RestrictedAccountView()
        case .app(let restricted):
            MainTabView()
                .environment(\.accountRestricted, restricted)
        }
    }
}

struct AccountUnderReviewNotice: View {
    var body: some View {
        WarningNoticeRow(
            message: OnboardingCopy.underReviewNotice, identifier: "accountUnderReviewNotice",
            systemImage: "exclamationmark.circle.fill"
        )
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .background(MonacoTheme.canvas)
    }
}

#Preview {
    let environment = AppEnvironment()
    SessionGateView()
        .environment(environment)
        .environment(environment.sessionStore)
        .environment(ToastCenter())
}

/// Why the app can't get past sign-in, and the two ways on: try again, or sign out. The restore
/// that couldn't reach Privy and the session the backend wouldn't open both end here.
///
/// Try again is the one filled button. Sign out is text under it: the way out has to be on
/// screen, but it is not what most members stuck here want.
struct SessionFailureView: View {
    let title: String
    let message: String
    /// Debug builds: what failed, in mono under the message.
    var detail: String? = nil
    let onRetry: () async -> Void
    let onSignOut: () async -> Void

    var body: some View {
        VStack(spacing: 0) {
            EmptyState(title: title, message: message)

            if let detail {
                Text(detail)
                    .font(MonacoTheme.Typo.dataCaption)
                    .foregroundStyle(MonacoTheme.tertiaryText)
                    .multilineTextAlignment(.center)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.horizontal, MonacoTheme.Space.l)
                    .padding(.bottom, MonacoTheme.Space.m)
                    .accessibilityIdentifier("sessionErrorDebugDetail")
            }

            Button {
                Task { await onRetry() }
            } label: {
                Text("Try again")
                    .frame(minWidth: 140)
            }
            .buttonStyle(.monacoPrimary)

            Button {
                Task { await onSignOut() }
            } label: {
                Text("Sign out")
                    .padding(.horizontal, MonacoTheme.Space.m)
            }
            .buttonStyle(.monacoText)
            .padding(.top, MonacoTheme.Space.s)
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .monacoCanvas()
    }
}

/// Home's shape while the session opens: the figure on the paper, the curve's slot, the balance
/// line and a ruled table of cabals, under Home's bar: the wordmark, and places for the bell and
/// the avatar. When the tabs arrive, the figure is already where Home puts it.
///
/// It used to be three rounded cards, the shape of a screen the app no longer has.
struct SessionGateSkeleton: View {
    var body: some View {
        NavigationStack {
            ScrollView { HomeShapedSkeleton() }
                .scrollDisabled(true)
                .monacoCanvas()
                .navigationTitle("")
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .topBarLeading) {
                        MonacoWordmark(.toolbar, isTitle: true)
                            .fixedSize()
                            .accessibilityHidden(true)
                    }
                    .withoutGlass()
                    ToolbarItem(placement: .topBarTrailing) {
                        SkeletonBlock(width: 44, height: 44, radius: 22)
                            .frame(width: 44, height: 44)
                    }
                    .withoutGlass()
                    ToolbarItem(placement: .topBarTrailing) {
                        SkeletonBlock(width: 32, height: 32, radius: 16)
                            .frame(width: 44, height: 44)
                    }
                    .withoutGlass()
                }
        }
    }
}

/// The loading shape Home and the gate share: `HomePortfolioSkeleton` for the money, then the
/// balance line and three cabal rows. The figure is the very view Home draws while it loads, so
/// the launch does not jump as the gate hands over to Home.
struct HomeShapedSkeleton: View {
    /// Where a row's rule starts: under the text, past the 44pt mark (see `MonacoRow`).
    private static let rowRuleInset = MonacoTheme.Space.gutter + 44 + MonacoTheme.Space.sm

    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.xl) {
            HomePortfolioSkeleton()
            balance
            cabals
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Loading")
    }

    /// The account balance: one ruled line with its coin, and the two text actions under it.
    private var balance: some View {
        MonacoGroupedList {
            HStack(spacing: MonacoTheme.Space.sm) {
                SkeletonBlock(width: 40, height: 40, radius: 20)
                    .frame(width: 44, height: 44)
                SkeletonBlock(width: 132, height: 14)
                Spacer(minLength: MonacoTheme.Space.sm)
                SkeletonBlock(width: 76, height: 14)
            }
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .padding(.vertical, MonacoTheme.Space.s)
            .frame(minHeight: MonacoRowLayout.minHeight)

            HStack(spacing: MonacoTheme.Space.l) {
                SkeletonBlock(width: 88, height: 12)
                SkeletonBlock(width: 68, height: 12)
            }
            .frame(minHeight: 44)
            .padding(.leading, Self.rowRuleInset)
            .padding(.bottom, MonacoTheme.Space.xs)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }

    /// "Your cabals": a header over three ruled rows, each a mark, a name over its pot, and the
    /// member's slice over its change.
    private var cabals: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
            SkeletonBlock(width: 128, height: 18)
                .frame(height: 27)
                .padding(.horizontal, MonacoTheme.Space.gutter)

            MonacoGroupedList {
                ForEach(0..<3, id: \.self) { index in
                    HStack(spacing: MonacoTheme.Space.sm) {
                        SkeletonBlock(width: 44, height: 44, radius: MonacoTheme.Radius.tile)
                        VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
                            SkeletonBlock(width: 144, height: 14)
                            SkeletonBlock(width: 88, height: 12)
                        }
                        Spacer(minLength: MonacoTheme.Space.sm)
                        VStack(alignment: .trailing, spacing: MonacoTheme.Space.s) {
                            SkeletonBlock(width: 68, height: 14)
                            SkeletonBlock(width: 40, height: 12)
                        }
                    }
                    .padding(.horizontal, MonacoTheme.Space.gutter)
                    .padding(.vertical, MonacoTheme.Space.s)
                    .frame(minHeight: MonacoRowLayout.minHeight)
                    .overlay(alignment: .bottom) {
                        if index < 2 {
                            MonacoRule()
                                .padding(.leading, Self.rowRuleInset)
                        }
                    }
                }
            }
        }
    }
}
