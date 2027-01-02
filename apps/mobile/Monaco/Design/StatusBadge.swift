import SwiftUI

extension View {
    fileprivate func outlineLabel(_ stroke: Color) -> some View {
        labelFrame().overlay { Capsule.monacoPill.strokeBorder(stroke, lineWidth: 1) }
    }

    fileprivate func labelFrame() -> some View {
        padding(.vertical, MonacoTheme.Space.xs)
            .padding(.horizontal, MonacoTheme.Space.sm)
            .frame(minHeight: MonacoTheme.Size.label)
    }
}

struct StatusBadge: View {
    enum Tone: CaseIterable, Equatable {
        case positive
        case negative
        case warn
        case neutral
        case attention
        case discussion

        var stroke: Color? {
            switch self {
            case .positive: return MonacoTheme.profitOutline
            case .negative: return MonacoTheme.lossOutline
            case .warn, .neutral, .discussion: return MonacoTheme.outline
            case .attention: return nil
            }
        }

        var label: Color {
            switch self {
            case .positive: return MonacoTheme.gain
            case .negative: return MonacoTheme.loss
            case .warn: return MonacoTheme.warning
            case .neutral: return MonacoTheme.secondaryText
            case .attention: return MonacoTheme.voteNeededLabel
            case .discussion: return MonacoTheme.discussionTint
            }
        }
    }

    private let text: String
    private let tone: Tone

    init(_ text: String, tone: Tone) {
        self.text = text
        self.tone = tone
    }

    var body: some View {
        if let stroke = tone.stroke {
            label.outlineLabel(stroke)
        } else {
            label.labelFrame().monacoMaterial(.count, in: .monacoPill)
        }
    }

    private var label: some View {
        Text(text)
            .font(MonacoTheme.Typo.captionStrong)
            .foregroundStyle(tone.label)
            .fixedSize(horizontal: false, vertical: true)
    }
}

struct PnLPill: View {
    enum Tone: Equatable {
        case gain
        case loss
        case muted

        var color: Color {
            switch self {
            case .gain: return MonacoTheme.profit
            case .loss: return MonacoTheme.loss
            case .muted: return MonacoTheme.secondaryText
            }
        }

        var stroke: Color {
            switch self {
            case .gain: return MonacoTheme.profitOutline
            case .loss: return MonacoTheme.lossOutline
            case .muted: return MonacoTheme.outline
            }
        }
    }

    private let text: String
    private let tone: Tone

    init(text: String, tone: Tone) {
        self.text = text
        self.tone = tone
    }

    var spokenText: String {
        guard tone != .muted else { return text }
        let parts = text.components(separatedBy: " · ")
        guard let figure = parts.first else { return text }
        let spoken = PnLSpeech.percent(figure)
        guard spoken != "unavailable" else { return text }
        return ([spoken] + parts.dropFirst()).joined(separator: ", ")
    }

    var body: some View {
        Text(text)
            .font(MonacoTheme.Typo.captionStrong.monospacedDigit())
            .foregroundStyle(tone.color)
            .lineLimit(1)
            .outlineLabel(tone.stroke)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(spokenText)
    }
}

struct EventPill: View {
    enum Kind: CaseIterable, Equatable {
        case proposal
        case cabal
        case buy
        case sell
        case priceMove
        case approved
        case discussion

        var title: String {
            switch self {
            case .proposal: return "Proposal"
            case .cabal: return "Cabal"
            case .buy: return "Buy"
            case .sell: return "Sell"
            case .priceMove: return "Price move"
            case .approved: return "Approved"
            case .discussion: return "Discussion"
            }
        }

        var stroke: Color {
            switch self {
            case .proposal, .cabal, .buy: return MonacoTheme.profitOutline
            case .sell: return MonacoTheme.lossOutline
            case .priceMove, .approved, .discussion: return MonacoTheme.outline
            }
        }

        var label: Color {
            switch self {
            case .proposal, .cabal: return StatusBadge.Tone.positive.label
            case .buy: return MonacoTheme.profit
            case .sell: return StatusBadge.Tone.negative.label
            case .priceMove, .approved: return StatusBadge.Tone.warn.label
            case .discussion: return StatusBadge.Tone.discussion.label
            }
        }
    }

    private let kind: Kind

    init(kind: Kind) {
        self.kind = kind
    }

    var body: some View {
        Text(kind.title)
            .font(MonacoTheme.Typo.captionStrong)
            .foregroundStyle(kind.label)
            .lineLimit(1)
            .outlineLabel(kind.stroke)
    }
}
