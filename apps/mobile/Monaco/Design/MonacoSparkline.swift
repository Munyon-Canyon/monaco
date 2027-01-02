import MonacoCore
import SwiftUI

/// The day's shape, at row size. One view for every list that draws one — the
/// Stocks tab, the mover cards and the cabal's holdings — so the three cannot
/// drift apart.
///
/// Built for lists first. The heights arrive already normalised from
/// `SparklineSeries`, so `body` does no arithmetic over the series; the path is a
/// `Shape`, which SwiftUI caches and redraws only when the rect or the heights
/// change; and there is no animation, because a line that animates on every cell
/// reuse is what makes a fast list feel slow. The draw-on belongs on the detail
/// chart, where there is one of them.
///
/// Decorative by design: the price and the day-change pill next to it say the same
/// thing in words, so this is hidden from VoiceOver rather than described badly.
struct Sparkline: View {
    let series: SparklineSeries
    /// Tinted by the day's sign, which comes from the reported day change rather
    /// than from the series: the change is measured against the previous close, so
    /// a stock can be down on the day while the drawn window slopes up.
    let tone: PnLTone
    var width: CGFloat = Sparkline.rowWidth
    var height: CGFloat = 24

    /// The shape's width in a list row. 48pt reads as a day's shape and leaves the row's
    /// words the room they need; at 56pt, with 4pt either side, the Stocks tab cut "your
    /// slice $294.70" down to "your slice $29…".
    static let rowWidth: CGFloat = 48

    /// A hair under the row height so the line never touches the separator.
    private static let lineWidth: CGFloat = 1.5
    private static let depth = CGSize(width: 4, height: -5)

    private var ink: MonacoRibbonInk {
        switch tone {
        case .profit: MonacoRibbonInk(.up)
        case .loss: MonacoRibbonInk(.down)
        case .flat: MonacoRibbonInk(.flat)
        }
    }

    var body: some View {
        let front = SparklineShape(heights: series.heights, inset: Self.lineWidth / 2)
        ZStack {
            SparklineRibbon(front: front, depth: Self.depth).fill(ink.middle.opacity(0.65))
            front.stroke(ink.light, style: StrokeStyle(lineWidth: Self.lineWidth, lineCap: .round, lineJoin: .round))
        }
        .padding(.top, -Self.depth.height)
        .padding(.trailing, Self.depth.width)
        .frame(width: width, height: height)
        .accessibilityHidden(true)
    }
}

nonisolated struct SparklineRibbon: Shape {
    let front: SparklineShape
    let depth: CGSize

    func path(in rect: CGRect) -> Path {
        let points = front.points(in: rect)
        var path = Path()
        for (from, to) in zip(points, points.dropFirst()) {
            path.addLines([
                from, to, CGPoint(x: to.x + depth.width, y: to.y + depth.height),
                CGPoint(x: from.x + depth.width, y: from.y + depth.height),
            ])
            path.closeSubpath()
        }
        return path
    }
}

nonisolated struct SparklineShape: Shape {
    let heights: [Double]
    var inset: CGFloat = 0

    func path(in rect: CGRect) -> Path { Path { $0.addLines(points(in: rect)) } }

    func points(in rect: CGRect) -> [CGPoint] {
        guard heights.count >= 2, rect.width > 0, rect.height > 0 else { return [] }

        let drawable = rect.insetBy(dx: 0, dy: inset)
        let step = drawable.width / CGFloat(heights.count - 1)
        return heights.enumerated().map { index, value in
            CGPoint(
                x: drawable.minX + CGFloat(index) * step,
                // A height of 1 is the window's high, which is the top of the box.
                y: drawable.maxY - CGFloat(value.clamped(to: 0...1)) * drawable.height
            )
        }
    }
}

nonisolated extension Double {
    fileprivate func clamped(to range: ClosedRange<Double>) -> Double {
        Swift.min(Swift.max(self, range.lowerBound), range.upperBound)
    }
}

#Preview {
    VStack(alignment: .leading, spacing: 16) {
        Sparkline(
            series: SparklineSeries(usdcMicros: Array(stride(from: 226_500_000, through: 232_000_000, by: 500_000)))!,
            tone: .profit)
        Sparkline(
            series: SparklineSeries(usdcMicros: Array(stride(from: 226_500_000, through: 218_500_000, by: -800_000)))!,
            tone: .loss)
        Sparkline(series: SparklineSeries(usdcMicros: Array(repeating: 100_000, count: 12))!, tone: .flat)
    }
    .padding()
    .monacoCanvas()
}
