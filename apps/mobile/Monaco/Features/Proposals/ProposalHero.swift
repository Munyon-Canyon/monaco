import MonacoAPI
import MonacoCore
import SwiftUI

struct ProposalHero: View {
    let model: ProposalDetailModel
    let summary: ProposalSummary
    let facts: ProposalFacts?
    let paused: Bool
    var onInfo: () -> Void = {}

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private static let avatarSize: CGFloat = 48
    private static let markSize: CGFloat = 40
    private static let chartHeight: CGFloat = 70
    private static let boxFill = 0.04
    private static let leadTracking: CGFloat = -0.4

    private var asset: ProposalAsset? { model.asset }
    private var isOpen: Bool { summary.state(now: .now).isOpen }
    private var isSell: Bool { summary.kind == "sell" }
    private var proposer: ProposalMember? { model.members.first { $0.id == summary.proposerID } }
    private var cabalName: String { summary.cabalName.isEmpty ? "Your cabal" : summary.cabalName }
    private var ruleChange: ProposalRuleChange? { summary.isRule ? summary.ruleChange : nil }
    private var timing: String {
        isOpen
            ? ProposalVoteCopy.timeLeft(until: summary.expiresAt, now: .now)
            : RelativeTimeFormatter.label(date: summary.createdAt, now: .now)
    }

    static func firstName(of name: String?) -> String? {
        name?.split(whereSeparator: \.isWhitespace).first.map(String.init)
    }

    static func proposedLabel(firstName: String, createdAt: Date, now: Date, calendar: Calendar) -> String {
        let elapsed = now.timeIntervalSince(createdAt)
        guard elapsed < 86_400 else {
            let day = ProposalStats.crestAge(since: createdAt, now: now, calendar: calendar)
            return "\(firstName) proposed this on \(day)"
        }
        let minutes = max(0, Int(elapsed / 60))
        if minutes < 1 { return "\(firstName) proposed this just now" }
        if minutes < 60 { return "\(firstName) proposed this \(minutes) \(minutes == 1 ? "minute" : "minutes") ago" }
        let hours = minutes / 60
        return "\(firstName) proposed this \(hours) \(hours == 1 ? "hour" : "hours") ago"
    }

    static func amountLabel(micros: Int64) -> String {
        micros % 1_000_000 == 0
            ? UsdAmountFormatter.format(micros: micros).replacingOccurrences(of: ".00", with: "")
            : UsdAmountFormatter.format(micros: micros)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.sm) {
            askerRow
            if let thesis = summary.thesis, !thesis.isEmpty {
                Text(thesis)
                    .font(MonacoTheme.Typo.lead)
                    .tracking(Self.leadTracking)
                    .foregroundStyle(MonacoTheme.primaryText)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .accessibilityIdentifier("proposal-reason")
            }
            tradeBox.padding(.top, MonacoTheme.Space.sm)
            if paused && isOpen {
                Text(ProposalCardCopy.pausedCaption(isSell: isSell))
                    .font(MonacoTheme.Typo.subhead)
                    .foregroundStyle(MonacoTheme.secondaryText)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("proposal-paused-caption")
            }
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
    }

    private var askerRow: some View {
        NavigationLink(value: AnyAppRoute(CabalRoute(id: summary.cabalID))) {
            HStack(spacing: MonacoTheme.Space.sm) {
                if let proposer {
                    MonacoAvatar(
                        photoURL: proposer.photoURL?.absoluteString, displayName: proposer.name,
                        size: Self.avatarSize, seed: proposer.id)
                } else {
                    CabalMark(groupId: summary.cabalID, name: cabalName, size: Self.avatarSize)
                }
                VStack(alignment: .leading, spacing: 0) {
                    Text(Self.firstName(of: proposer?.name) ?? cabalName)
                        .font(MonacoTheme.Typo.headline)
                        .foregroundStyle(MonacoTheme.primaryText)
                    Text(proposer == nil ? timing : "\(cabalName) \u{00B7} \(timing)")
                        .font(MonacoTheme.Typo.subhead)
                        .foregroundStyle(MonacoTheme.secondaryText)
                }
                .lineLimit(dynamicTypeSize.isAccessibilitySize ? nil : 1)
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.monacoPlain)
        .accessibilityLabel(askerLabel)
        .accessibilityHint("Opens the cabal")
        .accessibilityIdentifier("proposal-crest-line")
    }

    private var askerLabel: String {
        let asker = Self.firstName(of: proposer?.name).map {
            Self.proposedLabel(firstName: $0, createdAt: summary.createdAt, now: .now, calendar: .current)
        }
        return [asker, cabalName, isOpen ? timing : nil].compactMap { $0 }.joined(separator: ". ")
    }

    private var tradeBox: some View {
        let shape = RoundedRectangle(cornerRadius: MonacoTheme.Radius.box, style: .continuous)
        return Button(action: onInfo) {
            VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
                trade
                chart
            }
            .padding(MonacoTheme.Space.sm)
            .background(MonacoTheme.primaryText.opacity(Self.boxFill), in: shape)
            .overlay { shape.strokeBorder(MonacoTheme.border, lineWidth: 1) }
            .contentShape(shape)
        }
        .buttonStyle(.monacoPlain)
        .allowsHitTesting(facts?.info != nil)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(tradeLabel)
        .accessibilityAddTraits(facts?.info == nil ? [] : .isButton)
        .accessibilityHint(facts?.info == nil ? "" : Self.infoLabel(facts?.info))
        .accessibilityAction { if facts?.info != nil { onInfo() } }
        .accessibilityIdentifier("proposal-facts")
    }

    private var tradeLabel: String {
        let head = [tradeTitle, amountText].compactMap { $0 }.joined(separator: ", ")
        return [head + ".", facts?.spoken ?? sublines.map { $0 + "." }.joined(separator: " ")]
            .joined(separator: " ")
    }

    private var trade: some View {
        let layout =
            dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: MonacoTheme.Space.s))
            : AnyLayout(HStackLayout(spacing: MonacoTheme.Space.sm))
        return layout {
            if summary.isRule {
                SunkenGlyphMark(icon: .thesis, size: Self.markSize)
            } else {
                StockMark(
                    symbol: summary.symbol, displayName: summary.assetName(asset: asset),
                    assetKind: asset?.kind ?? .stock, size: Self.markSize, logoURL: asset?.logoURL)
            }
            VStack(alignment: .leading, spacing: 0) {
                Text(tradeTitle)
                    .font(MonacoTheme.Typo.headline)
                    .foregroundStyle(MonacoTheme.primaryText)
                ForEach(sublines, id: \.self) { line in
                    Text(line)
                        .font(MonacoTheme.Typo.subhead)
                        .foregroundStyle(MonacoTheme.secondaryText)
                        .multilineTextAlignment(.leading)
                }
            }
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, alignment: .leading)
            if let amountText {
                Text(amountText)
                    .moneyFigure(.row)
                    .foregroundStyle(MonacoTheme.primaryText)
            }
        }
    }

    @ViewBuilder private var chart: some View {
        if !summary.isRule, model.priceCurve?.isEmpty != true {
            MonacoRibbonChart(
                points: model.priceCurve ?? [], direction: model.priceDirection, inset: 0, selection: .constant(nil)
            )
            .frame(height: Self.chartHeight)
            .allowsHitTesting(false)
            .task(id: model.value?.summary.symbol) { await model.loadPriceCurve() }
        }
    }

    private var tradeTitle: String {
        if summary.isRule { return ProposalRuleCopy.heroTitle }
        let ticker =
            asset?.kind == .preIpo
            ? summary.assetName(asset: asset)
            : AssetSymbolFormatter.display(summary.symbol, kind: asset?.kind ?? .stock)
        return "\(isSell ? "Sell" : "Buy") \(ticker)"
    }

    private var sublines: [String] {
        if let ruleChange { return [ruleChange.title, ruleChange.changeLine] }
        let shares = ProposalResultCopy.filledShares(summary.swap) ?? facts?.shares ?? facts?.estimate
        return [shares, asset?.preIpo == nil ? nil : PreIpoCopy.proposalSubtitle].compactMap { $0 }
    }

    private var amountText: String? {
        guard !summary.isRule else { return nil }
        let micros = isSell ? TokenAmount.int64(summary.quoteOutAmount) : summary.usdcMicros
        return micros.flatMap { $0 > 0 ? Self.amountLabel(micros: $0) : nil }
    }

    static func infoLabel(_ info: ProposalFacts.Info?) -> String {
        info == .estimate ? "About the estimate" : "About price"
    }
}
