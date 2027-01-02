import MonacoAPI
import MonacoCore
import SwiftUI

enum CabalTreasuryTabSlot: CabalSection {
    static let isLive = true

    static func body(for context: CabalContext) -> some View {
        CabalTreasuryTab(cabalID: context.cabalID)
    }
}

enum CabalTreasuryCopy {
    static let historyHint = "Opens Treasury history"
    static let loading = "Loading the treasury"
    static let failedThing = "the treasury"
    static let botDetail = "Opens the propose chooser"
    static let cashTitle = "Cash"
    static let cashDetail = "Ready to use"
    static let noPositions = "No positions yet"
}

enum CabalTreasuryMetrics {
    static let rowsLead = -MonacoTheme.Space.sm
}

struct CabalTreasuryTab: View {
    let cabalID: String

    @Environment(AppEnvironment.self) private var environment
    @Environment(\.hostMainTab) private var hostMainTab

    var body: some View {
        CabalPotModelHost(cabalID: cabalID, showsLogos: true) { model in
            CabalTreasuryBody(model: model, cabalID: cabalID) { route in
                environment.navigator.open(route, in: hostMainTab ?? environment.navigator.selectedTab)
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("cabal-treasury")
    }
}

struct CabalTreasuryBody: View {
    let model: CabalPotModel?
    let cabalID: String
    let open: (any AppRoute) -> Void

    @Environment(ToastCenter.self) private var toasts
    @State private var showsChooser = false

    var body: some View {
        content
            .frame(maxWidth: .infinity, alignment: .leading)
            .onChange(of: model?.toast) { _, message in
                guard let model, let message else { return }
                toasts.current = MonacoToast(message: message)
                model.dismissToast()
            }
            .proposeChooser(isPresented: $showsChooser, cabalID: cabalID)
    }

    static func showsBotRow(isLaunched: Bool = LaunchFeatures.bots) -> Bool { isLaunched }

    @ViewBuilder private var content: some View {
        switch model?.state ?? .loading {
        case .idle, .loading:
            MonacoRowSkeleton(rows: 3, markShape: .tile, hasTrailing: true)
                .accessibilityElement()
                .accessibilityLabel(CabalTreasuryCopy.loading)
                .accessibilityIdentifier("cabal-holdings-loading")
        case .failed:
            MonacoErrorRow(thing: CabalTreasuryCopy.failedThing, identifier: "cabal-holdings-failed") {
                Task { await model?.load() }
            }
        case .loaded(let summary):
            if summary.state != .zero { loaded(summary.treasury) }
        }
    }

    private func loaded(_ rows: CabalTreasuryRows) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            MonacoSectionHeader(CabalTreasuryRows.positionsLabel)
                .padding(.horizontal, MonacoTheme.Space.gutter)
            MonacoGroupedList {
                ForEach(rows.positions) { position in
                    Button {
                        Haptics.selection()
                        open(CabalHoldingRoute(cabalID: cabalID, symbol: position.symbol))
                    } label: {
                        CabalTreasuryPositionRow(position: position, isLast: false)
                    }
                    .buttonStyle(.monacoRow)
                    .accessibilityIdentifier("cabal-holding-\(position.ticker)")
                }
                if Self.showsBotRow() { botRow }
                CabalTreasuryCashRow(cash: rows.cash)
            }
        }
    }

    private var botRow: some View {
        MonacoRow(
            title: CabalTreasuryRows.botLabel, trailingIsInteractive: true,
            leading: { SunkenGlyphMark(systemImage: MonacoIcon.bot.symbol, size: MonacoRowLayout.baseMarkSize) },
            trailing: {
                Toggle(CabalTreasuryRows.botLabel, isOn: Binding(get: { false }, set: { _ in showsChooser = true }))
                    .labelsHidden()
                    .accessibilityHint(CabalTreasuryCopy.botDetail)
                    .accessibilityIdentifier("cabal-treasury-bot-toggle")
            }
        )
        .accessibilityIdentifier("cabal-treasury-bot")
    }
}

struct CabalTreasuryPositionRow: View {
    let position: CabalTreasuryRows.Position
    let isLast: Bool

    var body: some View {
        MarketStockRow(
            name: position.name, subtitle: position.detail,
            mark: StockMark(
                symbol: position.symbol, displayName: position.name, assetKind: position.kind, logoURL: position.logoURL
            ),
            isLast: isLast
        ) {
            Text(position.value)
                .moneyFigure(.row)
                .foregroundStyle(MonacoTheme.ink)
                .lineLimit(1)
            trailing
        }
    }

    @ViewBuilder private var trailing: some View {
        switch position.trailing {
        case .change(let text, let direction):
            Text(text)
                .moneyFigure(.caption)
                .foregroundStyle(Self.color(direction))
                .lineLimit(1)
                .accessibilityLabel(PnLSpeech.percent(text))
        case .estimate(let text):
            Text(text)
                .font(MonacoTheme.Typo.caption)
                .foregroundStyle(MonacoTheme.secondaryText)
                .lineLimit(1)
        case .none:
            EmptyView()
        }
    }

    private static func color(_ direction: PortfolioSummary.Direction) -> Color {
        switch direction {
        case .up: MonacoTheme.gain
        case .down: MonacoTheme.loss
        case .flat: MonacoTheme.secondaryText
        }
    }
}

struct CabalTreasuryCashRow: View {
    let cash: CabalTreasuryRows.Cash

    @State private var showsInfo = false

    var body: some View {
        MonacoRow(
            title: CabalTreasuryCopy.cashTitle, subtitle: CabalTreasuryCopy.cashDetail, isLast: true,
            leading: { SunkenGlyphMark(systemImage: MonacoIcon.card.symbol, size: MonacoRowLayout.baseMarkSize) },
            trailing: {
                HStack(spacing: MonacoTheme.Space.xs) {
                    Text(cash.amount)
                        .moneyFigure(.row)
                        .foregroundStyle(MonacoTheme.ink)
                        .lineLimit(1)
                        .accessibilityLabel("Cash")
                        .accessibilityValue(cash.amount)
                    if LaunchFeatures.apy { infoButton }
                }
            }
        )
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("cabal-holdings-cash")
        .sheet(isPresented: $showsInfo) { CabalTreasuryApyInfoSheet() }
    }

    private var infoButton: some View {
        Button {
            showsInfo = true
        } label: {
            Image(systemName: MonacoIcon.info.symbol)
                .font(MonacoTheme.Typo.subhead)
                .foregroundStyle(MonacoTheme.tint)
                .frame(width: MonacoButtonMetrics.hitTarget, height: MonacoButtonMetrics.hitTarget)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel("About \(cash.apy)")
        .accessibilityIdentifier("cabal-treasury-apy-info")
    }
}

private struct CabalTreasuryApyInfoSheet: View {
    var body: some View {
        Text(ProfileCopy.apyInfo)
            .font(MonacoTheme.Typo.subhead)
            .foregroundStyle(MonacoTheme.secondaryText)
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .padding(.bottom, MonacoTheme.Space.m)
            .frame(maxWidth: .infinity, alignment: .leading)
            .monacoFittedSheet(title: ProfileCopy.apyInfoTitle, showsClose: true)
            .accessibilityIdentifier("cabal-treasury-apy-info-sheet")
    }
}
