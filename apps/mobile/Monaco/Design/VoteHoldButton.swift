import SwiftUI

enum VoteHoldPhase: Equatable {
    case idle
    case picked
    case dimmed
    case holding(progress: Double)
    case committed
    case disabled
}

struct VoteHoldButton: View {
    let side: VoteSide
    let count: Int?
    let phase: VoteHoldPhase

    static let height: CGFloat = 50
    private static let dimmedOpacity = 0.45
    private static let pickedRim: CGFloat = 1.5

    static func spokenLabel(side: VoteSide, count: Int?, isCommitted: Bool) -> String {
        let title = isCommitted ? "Voted \(side.title)" : side.title
        guard let count else { return title }
        return "\(title), \(count == 1 ? "1 vote" : "\(count) votes")"
    }

    static func sweepWidth(progress: Double, width: CGFloat) -> CGFloat {
        width * min(max(progress, 0), 1)
    }

    private var progress: Double? {
        switch phase {
        case .holding(let value): min(max(value, 0), 1)
        case .committed: 1
        case .idle, .picked, .dimmed, .disabled: nil
        }
    }

    private var isCommitted: Bool { phase == .committed }

    private var material: MonacoMaterial { side == .yes ? .go : .stop }

    var body: some View {
        HStack(spacing: MonacoTheme.Space.s) {
            Image(systemName: side.symbol)
            Text(side.title)
            if let count { Text("\(count)").monospacedDigit() }
        }
        .font(MonacoTheme.Typo.button)
        .foregroundStyle(phase == .disabled ? MonacoTheme.disabledLabel : MonacoTheme.primaryText)
        .lineLimit(1)
        .fixedSize(horizontal: true, vertical: true)
        .frame(maxWidth: .infinity, minHeight: Self.height)
        .background {
            if let progress {
                GeometryReader { geometry in
                    Color.clear
                        .monacoMaterial(material, in: .monacoPill, depth: 0)
                        .mask(alignment: .leading) {
                            Rectangle()
                                .frame(width: Self.sweepWidth(progress: progress, width: geometry.size.width))
                        }
                }
            }
        }
        .monacoMaterial(
            phase == .disabled ? .glassOff : .glass, in: .monacoPill, depth: MonacoTheme.Size.buttonEdge
        )
        .overlay {
            if phase == .picked {
                Capsule(style: .continuous)
                    .strokeBorder(MonacoTheme.primaryText, lineWidth: Self.pickedRim)
            }
        }
        .opacity(phase == .dimmed ? Self.dimmedOpacity : 1)
        .contentShape(Capsule(style: .continuous))
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Self.spokenLabel(side: side, count: count, isCommitted: isCommitted))
        .accessibilityAddTraits(phase == .picked || isCommitted ? .isSelected : [])
    }
}
