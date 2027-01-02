import SwiftUI

enum RankedRowMetrics {
    static let rankWidth: CGFloat = 24
    static let avatarSize: CGFloat = 40
    static let verticalPadding: CGFloat = 10
    static let columnGap: CGFloat = MonacoTheme.Space.sm
    static let movementGlyphSize: CGFloat = 8
    static let minHeight: CGFloat = MonacoRowLayout.minHeight
    static let placeMinHeight: CGFloat = 72
    static let bandInset: CGFloat = MonacoTheme.Space.s
    static let bandStroke: CGFloat = 1

    static let ruleInset = MonacoTheme.Space.gutter + rankWidth + columnGap + avatarSize + columnGap
}

enum RankedRowRank: Equatable {
    case ranked(Int, movement: Int?)
    case place(Int)
    case unranked
}

enum RankedRowSpeech {
    enum Glyph: Equatable {
        case up(Int)
        case down(Int)
        case none
    }

    static func glyph(for movement: Int?) -> Glyph {
        guard let movement, movement != 0 else { return .none }
        return movement > 0 ? .up(movement) : .down(-movement)
    }

    static func ordinal(_ rank: Int) -> String {
        let formatter = NumberFormatter()
        formatter.numberStyle = .ordinal
        formatter.locale = Locale(identifier: "en_US")
        return formatter.string(from: NSNumber(value: rank)) ?? "\(rank)"
    }

    static func spoken(
        rank: RankedRowRank, name: String, suffix: String? = nil, isYou: Bool, subtitle: String, figure: String,
        detail: String
    ) -> String {
        let named = name + (suffix ?? "")
        let person = isYou ? "\(named), you" : named
        let result = [figure.replacingOccurrences(of: "%", with: " percent"), detail]
            .filter { !$0.isEmpty }.joined(separator: ", ")
        switch rank {
        case .unranked:
            return ["Not ranked", person, [figure, detail].filter { !$0.isEmpty }.joined(separator: " "), subtitle]
                .filter { !$0.isEmpty }.joined(separator: ". ") + "."
        case .place(let place):
            return [ordinal(place), person, result, subtitle].filter { !$0.isEmpty }.joined(separator: ". ") + "."
        case .ranked(let place, let movement):
            var position = ordinal(place)
            switch glyph(for: movement) {
            case .up(let places): position += ", up \(places)"
            case .down(let places): position += ", down \(places)"
            case .none: break
            }
            return [position, person, result, subtitle].filter { !$0.isEmpty }.joined(separator: ". ") + "."
        }
    }
}

struct RankedRow<Leading: View>: View {
    typealias Rank = RankedRowRank

    let rank: Rank
    let name: String
    let suffix: String?
    let isYou: Bool
    let subtitle: String
    let figure: String
    let detail: String
    let isYouBand: Bool
    let detailColor: Color
    @ViewBuilder let leading: Leading

    init(
        rank: Rank, name: String, suffix: String? = nil, isYou: Bool, subtitle: String, figure: String,
        detail: String, isYouBand: Bool? = nil, detailColor: Color = MonacoTheme.secondaryText,
        @ViewBuilder leading: () -> Leading
    ) {
        self.rank = rank
        self.name = name
        self.suffix = suffix
        self.isYou = isYou
        self.subtitle = subtitle
        self.figure = figure
        self.detail = detail
        self.isYouBand = isYouBand ?? isYou
        self.detailColor = detailColor
        self.leading = leading()
    }

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.colorSchemeContrast) private var contrast
    @ScaledMetric(relativeTo: .footnote) private var movementGlyphSize = RankedRowMetrics.movementGlyphSize

    private var isPlace: Bool {
        if case .place = rank { return true }
        return false
    }

    private var layout: MonacoRowLayout {
        MonacoRowLayout(dynamicTypeSize: dynamicTypeSize)
    }

    var body: some View {
        Group {
            if layout.isStacked {
                VStack(alignment: .leading, spacing: MonacoTheme.Space.s) {
                    HStack(spacing: RankedRowMetrics.columnGap) {
                        rankColumn
                        avatar
                        labels
                    }
                    trailing(alignment: .leading)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
            } else {
                HStack(spacing: RankedRowMetrics.columnGap) {
                    rankColumn
                    avatar
                    labels
                    trailing(alignment: .trailing)
                        .layoutPriority(1)
                }
            }
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .padding(.vertical, RankedRowMetrics.verticalPadding)
        .frame(minHeight: isPlace ? RankedRowMetrics.placeMinHeight : RankedRowMetrics.minHeight)
        .background {
            if isYouBand {
                let band = RoundedRectangle(cornerRadius: MonacoTheme.Radius.compact, style: .continuous)
                band.fill(MonacoTheme.surface)
                    .overlay {
                        if isPlace || contrast == .increased {
                            band.strokeBorder(MonacoTheme.hairline, lineWidth: RankedRowMetrics.bandStroke)
                        }
                    }
                    .padding(.horizontal, RankedRowMetrics.bandInset)
            }
        }
        .overlay(alignment: .bottom) {
            if !isYouBand, !isPlace {
                MonacoRule(color: MonacoTheme.hairline)
                    .padding(.leading, layout.isStacked ? MonacoTheme.Space.gutter : RankedRowMetrics.ruleInset)
            }
        }
        .contentShape(Rectangle())
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(
            RankedRowSpeech.spoken(
                rank: rank, name: name, suffix: suffix, isYou: isYou, subtitle: subtitle, figure: figure, detail: detail
            ))
    }

    private var avatar: some View {
        leading.frame(width: RankedRowMetrics.avatarSize, height: RankedRowMetrics.avatarSize)
    }

    private var rankColumn: some View {
        VStack(spacing: 0) {
            switch rank {
            case .unranked:
                Text("–")
                    .font(MonacoTheme.Typo.rank)
                    .foregroundStyle(MonacoTheme.secondaryText)
            case .place(let place):
                placeText(place)
            case .ranked(let place, let movement):
                placeText(place)
                movementMark(movement)
            }
        }
        .fixedSize()
        .frame(minWidth: RankedRowMetrics.rankWidth)
    }

    private func placeText(_ place: Int) -> some View {
        Text("\(place)")
            .font(MonacoTheme.Typo.rank)
            .foregroundStyle(MonacoTheme.primaryText)
            .lineLimit(1)
    }

    @ViewBuilder private func movementMark(_ movement: Int?) -> some View {
        switch RankedRowSpeech.glyph(for: movement) {
        case .up(let places):
            movementLabel(symbol: "arrowtriangle.up.fill", places: places)
        case .down(let places):
            movementLabel(symbol: "arrowtriangle.down.fill", places: places)
        case .none:
            Text("–")
                .font(MonacoTheme.Typo.caption)
                .foregroundStyle(MonacoTheme.secondaryText)
        }
    }

    private func movementLabel(symbol: String, places: Int) -> some View {
        HStack(spacing: MonacoTheme.Space.xs) {
            Image(systemName: symbol)
                .font(.system(size: movementGlyphSize))
            Text("\(places)")
                .font(MonacoTheme.Typo.caption)
        }
        .foregroundStyle(MonacoTheme.secondaryText)
    }

    private var labels: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
            nameText
                .lineLimit(layout.titleLineLimit)
                .truncationMode(.tail)
            if !subtitle.isEmpty {
                Text(subtitle)
                    .font(MonacoTheme.Typo.subhead)
                    .foregroundStyle(MonacoTheme.secondaryText)
                    .lineLimit(layout.subtitleLineLimit)
                    .truncationMode(.tail)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var nameText: Text {
        var text = Text(name).font(MonacoTheme.Typo.headline).foregroundStyle(MonacoTheme.primaryText)
        if let suffix {
            text = text + Text(suffix).font(MonacoTheme.Typo.headline).foregroundStyle(MonacoTheme.secondaryText)
        }
        guard isYou else { return text }
        return text + Text(" · you").font(MonacoTheme.Typo.headline).foregroundStyle(MonacoTheme.secondaryText)
    }

    private func trailing(alignment: HorizontalAlignment) -> some View {
        VStack(alignment: alignment, spacing: MonacoTheme.Space.xs) {
            Text(figure)
                .font(MonacoTheme.Typo.headline)
                .monospacedDigit()
                .foregroundStyle(MonacoTheme.primaryText)
            Text(detail)
                .font(MonacoTheme.Typo.subhead)
                .foregroundStyle(detailColor)
        }
        .fixedSize(horizontal: !layout.isStacked, vertical: false)
    }
}
