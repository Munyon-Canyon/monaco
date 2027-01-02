import MonacoCore
import SwiftUI

struct ProposeAmountSeed {
    var amount = ""
    var thesis = ""
    var requestsReview = false
    var opensReview = false
    var sendsReview = false
}

struct ProposeAmountScreen: View {
    let stock: ProposeStock
    var seed = ProposeAmountSeed()
    private let cabalID: String
    private let onChangeCabal: ((Int64) -> Void)?
    @Environment(AppEnvironment.self) private var environment
    @Environment(\.dismiss) private var dismiss
    @State private var showsReview = false
    @State private var model: ProposeAmountModel
    @State private var reviewMemory = MonacoCore.ProposeReviewMemory()
    @State private var amountText = ""
    @State private var context = MonacoCore.ProposeCabalContext()

    init(
        service: MonacoCore.ProposeService, cabalID: String, stock: ProposeStock, trade: ProposeTrade? = nil,
        bestChains: AssetBestChainStore? = nil, initialAmountMicros: Int64? = nil,
        onChangeCabal: ((Int64) -> Void)? = nil
    ) {
        self.stock = stock
        self.cabalID = cabalID
        self.onChangeCabal = onChangeCabal
        if let micros = initialAmountMicros, micros > 0 {
            _amountText = State(initialValue: "\(ProposeMath.usd(fromMicros: micros))")
        }
        let trade = trade ?? .buy(symbol: stock.symbol, kind: stock.assetKind, tokenDecimals: stock.tokenDecimals)
        _model = State(
            initialValue: ProposeAmountModel(
                service: service, cabalID: cabalID, trade: trade, clock: ContinuousClock(), bestChains: bestChains,
                initialAmountMicros: initialAmountMicros))
    }

    static let markSize: CGFloat = 48

    private var displayName: String { AssetDisplayName.format(catalogName: stock.name, kind: stock.assetKind) }
    private var operation: String { model.trade.isSell ? "Sell" : "Buy" }

    var body: some View {
        Group {
            if !model.trade.isSell, model.cashFailed {
                EmptyState.loadFailed(identifier: "propose-amount-cash-error") { Task { await model.load() } }
                    .frame(maxHeight: .infinity, alignment: .top)
            } else {
                keypad
            }
        }
        .monacoCanvas()
        .monacoTabBarHidden()
        .task { await model.load() }
        .task { await model.prefetchBestChain() }
        .task { await applySeed() }
        .task { await context.load(api: environment.api, cabalID: cabalID) }
        .task {
            guard !model.trade.isSell,
                let asset = try? await ProposalsRepository(api: environment.api).asset(symbol: stock.symbol)
            else { return }
            model.resolveAsset(kind: asset.kind, decimals: asset.decimals)
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("propose-amount-screen")
    }

    private var keypad: some View {
        AmountKeypadScreen(
            amountText: $amountText,
            state: AmountKeypadState(model.keypadState),
            line: line.map { AmountKeypadLine(text: $0) },
            presets: presets,
            max: max,
            action: AmountKeypadAction(
                title: model.reviewTitle, isWorking: model.isLoading,
                isEnabled: model.previewFailed || model.reviewEnabled(assetName: stock.name)
            ) {
                if model.previewFailed { model.retryPreview() } else { review() }
            },
            onClose: { dismiss() },
            header: { header }
        )
        .toolbar(.hidden, for: .navigationBar)
        .navigationBarBackButtonHidden()
        .onChange(of: amountText) { _, value in
            model.setAmount(micros: AmountText.micros(value) ?? 0)
        }
        .navigationDestination(isPresented: $showsReview) {
            if let preview = model.preview {
                ProposeReviewScreen(
                    service: MonacoCore.LiveProposeService(api: environment.api), cabalID: cabalID,
                    draft: model.draft, preview: preview, trade: model.trade, buyName: displayName,
                    bestChain: model.previewBestChain, logoURL: stock.logoURL, memory: reviewMemory,
                    sendsOnAppear: seed.sendsReview)
            }
        }
    }

    private var line: String? {
        if case .invalid = model.keypadState { return nil }
        return model.message(assetName: stock.name) ?? model.keypadLine
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
            HStack(spacing: MonacoTheme.Space.sm) {
                StockMark(
                    symbol: stock.symbol, displayName: stock.name, assetKind: stock.assetKind, size: Self.markSize,
                    logoURL: stock.logoURL)
                VStack(alignment: .leading, spacing: 0) {
                    Text("\(operation) \(AssetSymbolFormatter.display(stock.symbol, kind: stock.assetKind))")
                        .font(MonacoTheme.Typo.headline).foregroundStyle(MonacoTheme.primaryText)
                        .fixedSize(horizontal: false, vertical: true)
                        .accessibilityAddTraits(.isHeader)
                        .accessibilityIdentifier("propose-amount-operation")
                    source
                }
                Spacer(minLength: 0)
            }
            if case .sell(let holding) = model.trade, holding.locations.count > 1 {
                ProposeLocationSection(holding: holding, choose: model.chooseLocation)
            }
        }
    }

    @ViewBuilder private var source: some View {
        if let onChangeCabal {
            Button {
                onChangeCabal(model.amountMicros)
            } label: {
                HStack(spacing: MonacoTheme.Space.xs) {
                    sourceLine
                    Image(systemName: "chevron.down").font(MonacoTheme.Typo.tab)
                        .foregroundStyle(MonacoTheme.secondaryText)
                }
                .frame(minHeight: MonacoTheme.Size.buttonSmall)
                .contentShape(Rectangle())
            }
            .buttonStyle(.monacoPlain)
            .padding(.vertical, -MonacoTheme.Space.sm)
            .accessibilityHint("Changes the cabal")
            .accessibilityIdentifier("amount-keypad-source")
        } else {
            sourceLine
                .accessibilityElement(children: .combine)
                .accessibilityIdentifier("amount-keypad-source")
        }
    }

    private var sourceLine: some View {
        Text(context.name.map { ProposeFlowCopy.cabalHas($0, sourceDetail) } ?? sourceDetail ?? " ")
            .font(MonacoTheme.Typo.subhead)
            .foregroundStyle(MonacoTheme.secondaryText)
            .multilineTextAlignment(.leading)
            .fixedSize(horizontal: false, vertical: true)
            .monacoPrivate()
    }

    private var sourceDetail: String? {
        if case .sell(let holding) = model.trade { return holding.heldQuantity }
        return model.spendableCashMicros.map { UsdAmountFormatter.format(flooredMicros: $0) }
    }

    private func applySeed() async {
        guard !seed.amount.isEmpty else { return }
        amountText = seed.amount
        model.setThesis(seed.thesis)
        guard seed.requestsReview else { return }
        for _ in 0..<50 where !model.reviewEnabled(assetName: stock.name) {
            try? await Task.sleep(for: .milliseconds(100))
        }
        if seed.opensReview { showsReview = true } else { review() }
    }

    private func review() {
        if model.reviewEnabled(assetName: stock.name) { showsReview = true }
    }

    private var presets: [AmountPreset] {
        [
            .fraction(0.1, label: "10%"), .fraction(0.25, label: "25%"), .fraction(0.5, label: "50%"),
            .fraction(1, label: model.trade.isSell ? "All" : "Max"),
        ]
    }

    private var max: Decimal? { model.maxMicros.flatMap(ProposeMath.usd(fromMicros:)) }
}

extension AmountKeypadState {
    init(_ value: AmountKeypadStateValue) {
        switch value {
        case .empty: self = .empty
        case .typed: self = .typed
        case .invalid(let limitLine, let slot): self = .invalid(limitLine: limitLine, slot: slot)
        case .settled(let line): self = .settled(line: line)
        }
    }
}
