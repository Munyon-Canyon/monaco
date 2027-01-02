import MonacoAPI
import MonacoCore
import SwiftUI

struct HomeMoneyActions: View {
    let display: HomeBalanceDisplay
    var isQuiet = false
    var status: String?
    var arrivingMicros: Int64 = 0
    var retry: (() -> Void)?

    @Environment(\.depositNavigator) private var depositNavigator

    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
            MonacoButtonPair {
                deposit.accessibilityIdentifier("home-add-money-link")
                NavigationLink("Withdraw", value: AnyAppRoute(WithdrawRoute()))
                    .buttonStyle(.monacoSecondary)
                    .accessibilityIdentifier("home-withdraw-link")
            }
            if let retry {
                MonacoErrorRow(
                    thing: "your balance", identifier: "home-balance-error", inset: false, retry: retry)
            }
            if let status {
                Text(status)
                    .font(MonacoTheme.Typo.caption)
                    .foregroundStyle(MonacoTheme.warning)
                    .accessibilityIdentifier("platform-balance-status")
            }
            if PlatformBalanceCard.showsArriving(display: display, micros: arrivingMicros) {
                HStack(spacing: MonacoTheme.Space.xs) {
                    Text(PlatformBalanceCard.arrivingLabel)
                        .font(MonacoTheme.Typo.caption)
                    MoneyText(
                        micros: UsdAmountFormatter.flooredToCents(arrivingMicros), style: .caption,
                        color: MonacoTheme.warning
                    )
                    .accessibilityIdentifier("platform-balance-arriving-value")
                }
                .foregroundStyle(MonacoTheme.warning)
                .accessibilityElement(children: .combine)
                .accessibilityIdentifier("platform-balance-arriving")
            }
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    @ViewBuilder private var deposit: some View {
        let button = Button("Deposit") { depositNavigator?.presentDeposit() }
        if isQuiet {
            button.buttonStyle(.monacoSecondary)
        } else {
            button.buttonStyle(.monacoPrimary)
        }
    }
}

struct HomeMoneyActionsSection: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(ScreenRefresh.self) private var refresh: ScreenRefresh?
    @Environment(PortfolioModel.self) private var portfolio: PortfolioModel?
    @Environment(\.homeReads) private var reads
    @Environment(\.scenePhase) private var scenePhase

    var body: some View {
        let state = environment.balance.state
        let gate = HomeGate(portfolio: portfolio, reads: reads, balance: state)
        let display = HomeBalanceDisplay.resolve(state)
        HomeMoneyActions(
            display: display,
            isQuiet: gate.firstUse,
            status: PlatformBalanceCard.statusLine(
                cardProcessing: environment.cardDeposit.isProcessing, pendingMicros: inFlight(state)),
            arrivingMicros: arriving(state),
            retry: HomeBalanceRowSection.showsRetryRow(state) && reads.showsOwnRow(.balance)
                ? { Task { await environment.balance.load() } } : nil
        )
        .homeSlotHidden(!gate.shows { $0.showsMoneyStrip })
        .onChange(of: HomeReadStatus(state), initial: true) { _, status in
            reads?.report(.balance, status)
        }
        .task {
            refresh?.register("balance") { await environment.balance.load() }
            await environment.balance.loadIfNeeded()
        }
        .task {
            await environment.cardDeposit.observe()
        }
        .onChange(of: scenePhase) { _, phase in
            guard phase == .active else { return }
            Task { await environment.cardDeposit.foregrounded() }
        }
    }

    private func inFlight(_ state: LoadState<AccountBalance>) -> Int64 {
        if case .loaded(let balance) = state { return balance.inFlightMicros }
        return 0
    }

    private func arriving(_ state: LoadState<AccountBalance>) -> Int64 {
        if case .loaded(let balance) = state { return balance.arrivingMicros }
        return 0
    }
}
