import MonacoCore
import SwiftUI

enum HomeFirstUseSlot: HomeSection {
    static let isLive = true

    static func body(for context: Void) -> some View {
        HomeFirstUse()
    }
}

private struct HomeFirstUse: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(PortfolioModel.self) private var portfolio: PortfolioModel?
    @Environment(\.homeReads) private var reads
    @State private var joining = false

    var body: some View {
        let gate = HomeGate(portfolio: portfolio, reads: reads, balance: environment.balance.state)
        let hidden = !gate.firstUse || gate.sharedFailure
        VStack(spacing: MonacoTheme.Space.s) {
            if !hidden { content }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("home-cabals-empty")
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .frame(maxWidth: .infinity)
        .homeSlotHidden(hidden)
        .sheet(isPresented: $joining) { JoinLinkSheet() }
    }

    @ViewBuilder private var content: some View {
        Color.clear
            .frame(height: MonacoTheme.Size.hero)
            .overlay { Image("cover-07").resizable().scaledToFill() }
            .clipShape(RoundedRectangle(cornerRadius: MonacoTheme.Radius.card, style: .continuous))
            .accessibilityHidden(true)
        Text("Trade with\nyour friends.")
            .moneyFigure(.home)
            .foregroundStyle(MonacoTheme.ink)
            .multilineTextAlignment(.center)
            .fixedSize(horizontal: false, vertical: true)
            .accessibilityAddTraits(.isHeader)
            .padding(.vertical, MonacoTheme.Space.m)
        Button("Start a cabal") { environment.navigator.open(CreateCabalRoute(), in: .home) }
            .buttonStyle(.monacoPrimary)
            .accessibilityIdentifier("home-first-use-start")
        Button("Join a cabal") { joining = true }
            .buttonStyle(.monacoSecondary)
            .accessibilityIdentifier("home-first-use-join")
    }
}
