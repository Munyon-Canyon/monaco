import MonacoCore
import SwiftUI
import Testing
import UIKit

@testable import Monaco

/// `MoneyFont` builds its `@ScaledMetric` bases from `MoneyStyle.baseSize`, so these assertions
/// are over the numbers that actually render. The values are the redesign's money roles
/// (`designs/tokens.json`): typed amount 52 bold, balances 40 semibold, row 17.
struct MoneyStyleScalingTests {
    @Test func everyStyleHasItsDesignSize() {
        #expect(MoneyStyle.entry.baseSize == 88)
        #expect(MoneyStyle.amount.baseSize == 52)
        #expect(MoneyStyle.hero.baseSize == 40)
        #expect(MoneyStyle.home.baseSize == 40)
        #expect(MoneyStyle.display.baseSize == 28)
        #expect(MoneyStyle.large.baseSize == 22)
        #expect(MoneyStyle.card.baseSize == 20)
        #expect(MoneyStyle.row.baseSize == 17)
        #expect(MoneyStyle.caption.baseSize == 15)
    }

    @Test func stylesScaleAgainstTheTextStyleOfTheirSize() {
        #expect(MoneyStyle.hero.textStyle == .largeTitle)
        #expect(MoneyStyle.home.textStyle == .largeTitle)
        #expect(MoneyStyle.display.textStyle == .title)
        #expect(MoneyStyle.large.textStyle == .title2)
        #expect(MoneyStyle.card.textStyle == .title3)
        #expect(MoneyStyle.row.textStyle == .body)
        #expect(MoneyStyle.caption.textStyle == .subheadline)
    }

    @Test func weightsMatchTheDesign() {
        #expect(MoneyStyle.amount.weight == .bold)
        #expect(MoneyStyle.hero.weight == .semibold)
        #expect(MoneyStyle.home.weight == .semibold)
        #expect(MoneyStyle.display.weight == .heavy)
        #expect(MoneyStyle.large.weight == .bold)
        #expect(MoneyStyle.card.weight == .semibold)
        #expect(MoneyStyle.row.weight == .semibold)
        #expect(MoneyStyle.caption.weight == .semibold)
    }

    @Test func theLargeFiguresTightenTheirTrackingAndRowsDoNot() {
        #expect(MoneyStyle.display.tracking == -0.5)
        #expect(MoneyStyle.home.tracking == -1.4)
        #expect(MoneyStyle.hero.tracking == -1.4)
        #expect(MoneyStyle.row.tracking == 0)
    }
}

struct FTokenTests {
    @Test func spacingMatchesF() {
        #expect(MonacoTheme.Space.gutter == 16)
        #expect(MonacoTheme.Space.section == 16)
        #expect(MonacoTheme.Space.root == 24)
        #expect(MonacoTheme.Space.cardPadding == 12)
        #expect(MonacoTheme.Space.titleGap == 6)
        #expect(MonacoTheme.Space.stackGap == 8)
        #expect(MonacoTheme.Space.tabClear == 104)
        #expect(MonacoTheme.Space.homeClear == 40)
        #expect(SectionHeaderMetrics.topSpacing == MonacoTheme.Space.section)
        #expect(SectionHeaderMetrics.bottomSpacing == MonacoTheme.Space.titleGap)
    }

    @Test func radiiMatchF() {
        #expect(MonacoTheme.Radius.card == 26)
        #expect(MonacoTheme.Radius.cardTight == 26)
        #expect(MonacoTheme.Radius.button == 14)
        #expect(MonacoTheme.Radius.shareCard == 32)
        #expect(MonacoTheme.Radius.small == 14)
        #expect(MonacoTheme.Radius.compact == 26)
        #expect(MonacoTheme.Radius.inner == 14)
        #expect(MonacoTheme.Radius.art == 14)
        #expect(MonacoTheme.Radius.field == 14)
        #expect(MonacoTheme.Radius.tile == 14)
        #expect(MonacoTheme.Radius.squircleFraction == 0.318)
    }

    @Test func innerRadiusIsConcentric() {
        #expect(MonacoTheme.Radius.inner(of: 26, padding: 12) == 14)
        #expect(
            MonacoTheme.Radius.inner(of: MonacoTheme.Radius.card, padding: MonacoTheme.Space.cardPadding)
                == MonacoTheme.Radius.inner)
        #expect(MonacoTheme.Radius.inner(of: 10, padding: 12) == 0)
    }

    @Test func reactionChipIsSmallOnTheScreenAndBigUnderTheFinger() {
        let chip = MonacoTheme.ReactionChipMetrics.self
        #expect(chip.visibleHeight == 24)
        #expect(chip.tapSize == 44)
        #expect(chip.minWidth == 44)
        #expect(chip.horizontalPadding == 8)
        #expect(chip.gap == 4)
    }

    @Test func theFeedLogoIs36() {
        #expect(StockMarkSize.feed.rawValue == 36)
    }
}

@MainActor
struct SectionStackLayoutTests {
    @Test func aZeroHeightSectionTakesNoGap() {
        let host = UIHostingController(
            rootView: SectionStackLayout(spacing: SectionStackMetrics.spacing) {
                Color.red.frame(height: 10)
                Color.clear.frame(height: 0)
                Color.red.frame(height: 10)
            })
        let size = host.sizeThatFits(in: CGSize(width: 390, height: CGFloat.greatestFiniteMagnitude))
        #expect(size.height == 20 + SectionStackMetrics.spacing)
    }
}

@MainActor
struct V3LargeTextLayoutTests {
    private static let phone = CGSize(width: 390, height: CGFloat.greatestFiniteMagnitude)

    private static func fitted(_ view: some View, at size: DynamicTypeSize) -> CGSize {
        UIHostingController(rootView: view.environment(\.dynamicTypeSize, size)).sizeThatFits(in: phone)
    }

    private static let items = [
        StatItem(label: "Units", value: "30.0000"),
        StatItem(label: "Average buy", value: "$412.40"),
        StatItem(label: "Cost", value: "$12,372.00"),
        StatItem(label: "Value", value: "$13,950.00"),
    ]

    @Test(arguments: [DynamicTypeSize.large, .xxLarge, .xxxLarge, .accessibility1, .accessibility5])
    func thePickerLabelWrapsAtAccessibilitySizesAndTheKeypadSourceFromXxxLarge(size: DynamicTypeSize) {
        #expect(MonacoMenuSelect<String>.wraps(at: size) == size.isAccessibilitySize)
        #expect(AmountKeypadSourceLayout.wraps(at: size) == (size >= .xxxLarge))
    }

    @Test func theMoneyStripWrapsOnceTheFiguresStopFittingOneLine() {
        let strip = MoneyStrip(netWorth: "$1,234,567.89", cash: "$500,000.00", depositTitle: "Deposit", onDeposit: {})
        let inline = Self.fitted(strip, at: .large).height
        let wrapped = Self.fitted(strip, at: .xxxLarge).height
        #expect(wrapped > inline, "the strip is \(inline)pt at large and \(wrapped)pt at xxxLarge")
    }

    @Test func theStatGridKeepsTwoColumnsUntilAccessibilitySizesThenStacks() {
        let grid = StatGrid(items: Self.items)
        let twoColumns = Self.fitted(grid, at: .xxxLarge).height
        let stacked = Self.fitted(grid, at: .accessibility1).height
        #expect(twoColumns < 4 * StatMetrics.cellMinHeight, "two columns at xxxLarge: \(twoColumns)pt")
        #expect(stacked >= 4 * StatMetrics.cellMinHeight, "one column at accessibility1: \(stacked)pt")
    }

    @Test func theTwoStatRuleStacksAtAccessibility1AndNotBefore() {
        let one = [StatItem(label: "Your share", value: "$7,000.00")]
        let two = one + [StatItem(label: "Cash", value: "$5,100.00")]
        #expect(
            Self.fitted(StatPair(items: two), at: .xxxLarge).height
                == Self.fitted(StatPair(items: one), at: .xxxLarge).height)
        #expect(
            Self.fitted(StatPair(items: two), at: .accessibility1).height
                > Self.fitted(StatPair(items: one), at: .accessibility1).height)
    }

    @Test(arguments: DynamicTypeSize.allCases)
    func theCompactProminentButtonKeepsItsFortyFourPointHitFrame(size: DynamicTypeSize) {
        let button = Button("Deposit") {}.buttonStyle(.monacoCompactProminent)
        let fitted = Self.fitted(button, at: size)
        #expect(fitted.height >= MonacoButtonMetrics.hitTarget, "\(fitted.height)pt at \(size)")
    }

    private struct SegmentedProbe: View {
        let options: [String]
        @State private var selection: String

        init(_ options: [String]) {
            self.options = options
            _selection = State(initialValue: options[0])
        }

        var body: some View {
            MonacoSegmented(options, selection: $selection) { $0 }
                .padding(.horizontal, MonacoTheme.Space.gutter)
        }
    }

    @Test(arguments: [["Text message", "Email"], ["Discover", "Following"]])
    func aTwoOptionSegmentedStacksWhenItsLabelsStopFittingOneRow(options: [String]) {
        let probe = SegmentedProbe(options)
        let row = Self.fitted(probe, at: .large).height
        let stacked = Self.fitted(probe, at: .accessibility5).height
        #expect(stacked >= 2 * MonacoSegmentedMetrics.minHeight, "\(stacked)pt at AX5, \(row)pt at large")
        #expect(Self.fitted(probe, at: .xLarge).height == row, "the row must not change below xxLarge")
    }

    private struct RangeProbe: View {
        static let labels = ["1H", "1D", "1W", "1M", "3M", "6M", "All"]

        var body: some View {
            MonacoRangeChips(
                ranges: Self.labels, selection: "1M", identifierPrefix: "probe", label: { $0 }, onSelect: { _ in })
        }
    }

    private static func idealWidth(of text: String, at size: DynamicTypeSize) -> CGFloat {
        let host = UIHostingController(
            rootView: Text(text).font(MonacoTheme.Typo.subhead).fixedSize().environment(\.dynamicTypeSize, size))
        return host.sizeThatFits(in: CGSize(width: 1000, height: 100)).width
    }

    @Test func aSevenLabelRangeRowStaysOneRowAtXXXLarge() {
        let fitted = Self.fitted(RangeProbe().frame(width: 393), at: .xxxLarge)
        #expect(fitted.height < 2 * MonacoButtonMetrics.hitTarget, "\(fitted.height)pt")
    }

    @Test(arguments: [DynamicTypeSize.accessibility1, .accessibility5])
    func aSevenLabelRangeRowWrapsAtAccessibilitySizesInsteadOfCuttingALabel(size: DynamicTypeSize) {
        let fitted = Self.fitted(RangeProbe().frame(width: 393), at: size)
        #expect(fitted.width <= 393, "\(fitted.width)pt at \(size)")
        if size == .accessibility5 {
            #expect(fitted.height >= 2 * MonacoButtonMetrics.hitTarget, "\(fitted.height)pt at \(size)")
        }
        let rows = max(1, Int((fitted.height / MonacoButtonMetrics.hitTarget).rounded(.down)))
        let perRow = (RangeProbe.labels.count + rows - 1) / rows
        let widest = RangeProbe.labels.map { Self.idealWidth(of: $0, at: size) }.max() ?? 0
        #expect(widest <= 393 / CGFloat(perRow), "widest label \(widest)pt, \(perRow) per row at \(size)")
    }

    @Test func theSevenLabelRangeRowFitsThePhoneAtLargeSize() {
        #expect(Self.fitted(RangeProbe(), at: .large).width <= 393)
    }
}

@MainActor
struct FLargeTextLayoutRuleTests {
    private static let phone = CGSize(width: 390, height: CGFloat.greatestFiniteMagnitude)

    private static func fitted(_ view: some View, at size: DynamicTypeSize) -> CGSize {
        UIHostingController(rootView: view.environment(\.dynamicTypeSize, size)).sizeThatFits(in: phone)
    }

    private static func yesNo() -> some View {
        VoteHoldRow(
            yes: Color.red.frame(height: VoteHoldButton.height),
            no: Color.blue.frame(height: VoteHoldButton.height))
    }

    @Test func theVotePairStacksAtAccessibility1AndSitsSideBySideBefore() {
        #expect(VoteHoldButton.height == 50)
        #expect(Self.fitted(Self.yesNo(), at: .large).height == 50)
        #expect(Self.fitted(Self.yesNo(), at: .accessibility1).height > 50)
        #expect(Self.fitted(Self.yesNo(), at: .accessibility5).height > 50)
    }

    @Test func theStatRowGoesFourToTwoByTwoAtXXLargeAndOnePerRowAtAccessibility1() {
        let requested = StatMetrics.defaultColumns
        #expect(StatMetrics.columns(requested: requested, dynamicTypeSize: .xLarge) == 4)
        #expect(StatMetrics.columns(requested: requested, dynamicTypeSize: .xxLarge) == 2)
        #expect(StatMetrics.columns(requested: requested, dynamicTypeSize: .xxxLarge) == 2)
        #expect(StatMetrics.columns(requested: requested, dynamicTypeSize: .accessibility1) == 1)
        #expect(StatMetrics.columns(requested: requested, dynamicTypeSize: .accessibility5) == 1)
    }

    @Test func aRankedRowStacksNameOverRateAtAccessibility1AndNotBefore() {
        #expect(!MonacoRowLayout(dynamicTypeSize: .xxxLarge).isStacked)
        #expect(MonacoRowLayout(dynamicTypeSize: .accessibility1).isStacked)
        #expect(MonacoRowLayout(dynamicTypeSize: .accessibility5).isStacked)
    }

    @Test func aSheetScrollsItsContentFromXxxLargeEvenWhenFixed() {
        #expect(!MonacoSheetDetents.scrollsContent(declared: false, dynamicTypeSize: .xxLarge))
        #expect(MonacoSheetDetents.scrollsContent(declared: false, dynamicTypeSize: .xxxLarge))
        #expect(MonacoSheetDetents.scrollsContent(declared: false, dynamicTypeSize: .accessibility1))
        #expect(MonacoSheetDetents.scrollsContent(declared: true, dynamicTypeSize: .large))
    }

    @Test func aToastWrapsWithoutALineLimitAtAccessibilitySizes() {
        #expect(MonacoToastLayout.lineLimit(.large) == 2)
        #expect(MonacoToastLayout.lineLimit(.accessibility1) == nil)
        #expect(MonacoToastLayout.lineLimit(.accessibility5) == nil)
    }

    @Test func theAmountChipsFallIntoTwoByTwoAtAccessibility1() {
        let stacked = DynamicTypeSize.accessibility1.isAccessibilitySize
        #expect(AmountText.presetRows(4, stacked: stacked) == [[0, 1], [2, 3]])
        #expect(AmountText.presetRows(4, stacked: DynamicTypeSize.xxxLarge.isAccessibilitySize) == [[0, 1, 2, 3]])
    }

    private struct TabsProbe: View {
        @State private var selection = "Treasury"
        var body: some View {
            MonacoUnderlineTabs(["Treasury", "Rules", "Members", "Activity"], selection: $selection) { $0 }
        }
    }

    @Test(arguments: [DynamicTypeSize.large, .xxxLarge, .accessibility1, .accessibility5])
    func underlineTabsStayOneRowAndScrollInsteadOfWrapping(size: DynamicTypeSize) {
        let height = Self.fitted(TabsProbe(), at: size).height
        #expect(height >= MonacoUnderlineTabsMetrics.minHeight, "\(height)pt at \(size)")
        #expect(height < 2 * MonacoUnderlineTabsMetrics.minHeight + 16, "\(height)pt at \(size)")
    }

    @Test(arguments: [MonacoSheetDetents.review, .votes, .fitted])
    func theSheetHelperAddsLargeFromXxxLarge(sheet: MonacoSheetDetents) {
        let screen: CGFloat = 800
        let regular = sheet.detents(fittedHeight: 200, screenHeight: screen, dynamicTypeSize: .xxLarge)
        let stacked = sheet.detents(fittedHeight: 200, screenHeight: screen, dynamicTypeSize: .xxxLarge)
        let large = sheet.detents(fittedHeight: 200, screenHeight: screen, dynamicTypeSize: .accessibility1)
        #expect(!regular.contains(.large))
        #expect(stacked == regular + [.large])
        #expect(large == regular + [.large])
    }

    @Test(arguments: DynamicTypeSize.allCases)
    func theRemindControlKeepsItsFortyFourPointHit(size: DynamicTypeSize) {
        let control = RemindControl(isOn: false, onTitle: "Reminder set", action: {})
        #expect(Self.fitted(control, at: size).height >= RemindMetrics.target, "at \(size)")
        #expect(RemindMetrics.target == 44)
    }
}

struct RangeChipsLargeTextTests {
    @Test func rangeChipsScrollAtEveryAccessibilitySizeAndOnlyThere() {
        for size in DynamicTypeSize.allCases {
            #expect(MonacoPlainLabelMetrics.scrollsAlways(size) == size.isAccessibilitySize)
        }
    }
}
