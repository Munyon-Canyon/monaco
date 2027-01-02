import MonacoCore
import SwiftUI

nonisolated enum MonacoRibbonMetrics {
    static let depth = CGSize(width: 8, height: -10)
    static let samples = 121
    static let tones = 24
    static let headroom: CGFloat = 0.2
    static let maximumHeadroom: CGFloat = 34
    static let maximumFooting: CGFloat = 26
    static let front = StrokeStyle(lineWidth: 2.5, lineCap: .round, lineJoin: .round)

    static func point(at index: Int, of heights: MonacoRibbonHeights, in size: CGSize, inset: CGFloat) -> CGPoint {
        let top = min(maximumHeadroom, size.height * headroom)
        let bottom = min(maximumFooting, size.height * headroom)
        let run = size.width - 2 * inset - depth.width
        return CGPoint(
            x: inset + run * CGFloat(index) / CGFloat(max(heights.values.count - 1, 1)),
            y: top + (1 - heights.values[index]) * (size.height - top - bottom))
    }
}

nonisolated struct MonacoRibbonHeights: VectorArithmetic {
    var values: [Double]

    static let zero = MonacoRibbonHeights(values: [])

    var magnitudeSquared: Double { values.reduce(0) { $0 + $1 * $1 } }

    mutating func scale(by rhs: Double) {
        for index in values.indices { values[index] *= rhs }
    }

    static func + (lhs: Self, rhs: Self) -> Self { combined(lhs, rhs, +) }

    static func - (lhs: Self, rhs: Self) -> Self { combined(lhs, rhs, -) }

    private static func combined(_ lhs: Self, _ rhs: Self, _ apply: (Double, Double) -> Double) -> Self {
        let count = max(lhs.values.count, rhs.values.count)
        return MonacoRibbonHeights(
            values: (0..<count).map { index in
                apply(
                    lhs.values.indices.contains(index) ? lhs.values[index] : 0,
                    rhs.values.indices.contains(index) ? rhs.values[index] : 0)
            })
    }

    static func sampled(_ points: [CurvePoint], count: Int = MonacoRibbonMetrics.samples) -> Self {
        guard let first = points.first, let last = points.last, last.at > first.at else { return .zero }
        let low = points.map(\.value).min() ?? 0
        let span = Double((points.map(\.value).max() ?? 0) - low)
        guard span > 0 else { return MonacoRibbonHeights(values: Array(repeating: 0.5, count: count)) }
        let length = last.at.timeIntervalSince(first.at)
        var next = 1
        return MonacoRibbonHeights(
            values: (0..<count).map { index in
                let date = first.at.addingTimeInterval(length * Double(index) / Double(count - 1))
                while next < points.count - 1, points[next].at < date { next += 1 }
                let (before, after) = (points[next - 1], points[next])
                let gap = after.at.timeIntervalSince(before.at)
                let part = gap > 0 ? min(max(date.timeIntervalSince(before.at) / gap, 0), 1) : 1
                let value = Double(before.value - low) + Double(after.value - before.value) * part
                return value / span
            })
    }
}

struct MonacoMiniRibbon: View {
    let points: [CurvePoint]
    let direction: PortfolioSummary.Direction

    static let size = CGSize(width: 62, height: 34)
    private static let inset: CGFloat = 2
    private static let depth = CGSize(width: 6, height: -7)
    private static let samples = 9
    private static let front = StrokeStyle(lineWidth: 1.8, lineCap: .round, lineJoin: .round)

    var body: some View {
        Canvas { context, size in
            let heights = MonacoRibbonHeights.sampled(points, count: Self.samples).values
            guard heights.count > 1 else { return }
            let run = size.width - 2 * Self.inset - Self.depth.width
            let top = Self.inset - Self.depth.height
            let front = heights.enumerated().map { index, height in
                CGPoint(
                    x: Self.inset + run * CGFloat(index) / CGFloat(heights.count - 1),
                    y: top + (1 - height) * (size.height - top - Self.inset))
            }
            let back = front.map { CGPoint(x: $0.x + Self.depth.width, y: $0.y + Self.depth.height) }
            let ink = MonacoRibbonInk(direction)
            var face = Path { $0.addLines(front + back.reversed()) }
            face.closeSubpath()
            context.fill(face, with: .color(ink.face))
            context.stroke(Path { $0.addLines(front) }, with: .color(ink.light), style: Self.front)
        }
        .frame(width: Self.size.width, height: Self.size.height)
        .accessibilityHidden(true)
    }
}

struct MonacoRibbonChart: View {
    let points: [CurvePoint]
    let direction: PortfolioSummary.Direction
    var inset: CGFloat = MonacoTheme.Space.gutter
    var label: (Int) -> String? = { _ in nil }
    @Binding var selection: Int?

    @State private var width: CGFloat = 0
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.scrubSelectionPersists) private var selectionPersists

    private var span: CGFloat { max(width - 2 * inset - MonacoRibbonMetrics.depth.width, 1) }

    private var progress: Double {
        guard let selection, let first = points.first, let last = points.last, last.at > first.at else { return 1 }
        let at = points[min(selection, points.count - 1)].at
        return at.timeIntervalSince(first.at) / last.at.timeIntervalSince(first.at)
    }

    var body: some View {
        MonacoRibbonCanvas(
            heights: MonacoRibbonHeights.sampled(points), progress: progress, inset: inset, direction: direction
        )
        .animation(reduceMotion ? nil : .easeOut(duration: MonacoTheme.Motion.move), value: points)
        .overlay {
            if let selection, let text = label(selection) {
                MonacoChartTooltip(text: text, centerX: inset + span * progress, top: 0)
            }
        }
        .onGeometryChange(for: CGFloat.self) {
            $0.size.width
        } action: {
            width = $0
        }
        .background(
            MonacoChartHold(
                onBegan: { select(at: $0.x) }, onMoved: { select(at: $0.x) },
                onEnded: { if !selectionPersists { selection = nil } })
        )
        .sensoryFeedback(trigger: selection) { _, new in new == nil ? nil : .selection }
    }

    private func select(at x: CGFloat) {
        guard let first = points.first, let last = points.last else { return }
        let part = min(max((x - inset) / span, 0), 1)
        let date = first.at.addingTimeInterval(last.at.timeIntervalSince(first.at) * part)
        selection = points.indices.min {
            abs(points[$0].at.timeIntervalSince(date)) < abs(points[$1].at.timeIntervalSince(date))
        }
    }
}

struct MonacoRibbonInk {
    let middle: Color
    let deep: Color
    let light: Color

    var face: Color {
        switch direction {
        case .up: MonacoTheme.profitOutline
        case .down: MonacoTheme.lossOutline
        case .flat: middle
        }
    }

    private let direction: PortfolioSummary.Direction

    init(_ direction: PortfolioSummary.Direction) {
        self.direction = direction
        switch direction {
        case .up: (middle, deep, light) = (MonacoTheme.profit, Color(hex: 0x07391C), Color(hex: 0xC9FFDD))
        case .down: (middle, deep, light) = (MonacoTheme.loss, Color(hex: 0x3F100C), Color(hex: 0xFFD9D5))
        case .flat: (middle, deep, light) = (MonacoTheme.secondaryText, MonacoTheme.border, MonacoTheme.primaryText)
        }
    }
}

private struct MonacoRibbonCanvas: View, Animatable {
    var heights: MonacoRibbonHeights
    let progress: Double
    let inset: CGFloat
    let direction: PortfolioSummary.Direction

    var animatableData: MonacoRibbonHeights {
        get { heights }
        set { heights = newValue }
    }

    var body: some View {
        Canvas { context, size in draw(in: context, size: size) }
            .accessibilityHidden(true)
    }

    private func draw(in context: GraphicsContext, size: CGSize) {
        guard heights.values.count > 1 else { return }
        let depth = MonacoRibbonMetrics.depth
        let top = min(MonacoRibbonMetrics.maximumHeadroom, size.height * MonacoRibbonMetrics.headroom)
        let last = heights.values.count - 1
        let all = heights.values.indices.map {
            MonacoRibbonMetrics.point(at: $0, of: heights, in: size, inset: inset)
        }
        let shown = Array(all.prefix(max(2, Int((progress * Double(last)).rounded()) + 1)))
        let front = Path { $0.addLines(shown) }
        let ink = MonacoRibbonInk(direction)

        if shown.count < all.count {
            context.stroke(Path { $0.addLines(all) }, with: .color(ink.middle.opacity(0.25)), lineWidth: 2)
        }
        var area = front
        area.addLine(to: CGPoint(x: shown[shown.count - 1].x, y: size.height))
        area.addLine(to: CGPoint(x: inset, y: size.height))
        area.closeSubpath()
        context.fill(
            area,
            with: .linearGradient(
                Gradient(colors: [ink.middle.opacity(0.2), ink.middle.opacity(0.06), ink.middle.opacity(0)]),
                startPoint: CGPoint(x: 0, y: top), endPoint: CGPoint(x: 0, y: size.height)))
        context.drawLayer { shadow in
            shadow.addFilter(.blur(radius: 7))
            shadow.translateBy(x: 7, y: 17)
            shadow.stroke(front, with: .color(.black.opacity(0.5)), lineWidth: 12)
        }
        let tones = (0...MonacoRibbonMetrics.tones).map { step in
            ink.deep.mix(
                with: ink.middle, by: 0.18 + 0.52 * Double(step) / Double(MonacoRibbonMetrics.tones), in: .device)
        }
        for index in 1..<shown.count {
            let (from, to) = (shown[index - 1], shown[index])
            let (before, after) = (all[max(0, index - 3)], all[min(last, index + 2)])
            let slope = (before.y - after.y) / max(after.x - before.x, 1)
            let light = min(max(0.5 + slope * 0.55, 0), 1)
            let face = Path { path in
                path.addLines([
                    from, to, CGPoint(x: to.x + depth.width, y: to.y + depth.height),
                    CGPoint(x: from.x + depth.width, y: from.y + depth.height),
                ])
                path.closeSubpath()
            }
            let tone = GraphicsContext.Shading.color(tones[Int(light * Double(MonacoRibbonMetrics.tones))])
            context.fill(face, with: tone)
            context.stroke(face, with: tone, lineWidth: 0.9)
        }
        context.stroke(
            front.offsetBy(dx: depth.width, dy: depth.height), with: .color(ink.light.opacity(0.5)), lineWidth: 1)
        let end = shown[shown.count - 1]
        context.stroke(
            Path { path in
                path.move(to: end)
                path.addLine(to: CGPoint(x: end.x + depth.width, y: end.y + depth.height))
            }, with: .color(ink.light.opacity(0.8)), lineWidth: 1.5)
        context.stroke(front, with: .color(ink.light), style: MonacoRibbonMetrics.front)
    }
}
