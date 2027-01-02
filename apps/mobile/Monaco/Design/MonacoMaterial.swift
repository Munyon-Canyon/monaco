import SwiftUI

struct MonacoMaterial {
    let fill: [Gradient.Stop]
    var base: Color?
    var light: Color?
    var floor: Color?
    var rim: Color?
    var edge: Color?
    var shadow: MonacoTheme.ShadowLayer?
    var height: CGFloat?
}

extension InsettableShape where Self == Capsule {
    static var monacoPill: Capsule { Capsule(style: .circular) }
}

extension View {
    func monacoMaterial(
        _ material: MonacoMaterial, in shape: some InsettableShape, depth: CGFloat? = nil
    ) -> some View {
        background { MonacoMaterialSurface(material: material, shape: shape, depth: depth) }
    }

    func monacoCarved(in shape: some InsettableShape) -> some View {
        background {
            let well = MonacoTheme.Shadow.well
            ZStack {
                shape.fill(MonacoMaterial.carved.floor ?? .clear).offset(y: 1)
                shape.fill(
                    (MonacoMaterial.carved.base ?? .clear)
                        .shadow(.inner(color: well.color, radius: well.radius, y: well.y)))
            }
        }
    }
}

private struct MonacoMaterialSurface<S: InsettableShape>: View {
    let material: MonacoMaterial
    let shape: S
    let depth: CGFloat?

    private static var shadowRoom: CGFloat { 48 }

    @MonacoReduceTransparency private var reduceTransparency

    private var shadow: MonacoTheme.ShadowLayer? {
        guard let depth else { return material.shadow }
        return depth < MonacoTheme.Size.buttonEdge ? MonacoTheme.Shadow.buttonPressed : MonacoTheme.Shadow.button
    }

    var body: some View {
        ZStack {
            if let shadow {
                shape.fill(.black)
                    .shadow(color: shadow.color, radius: shadow.radius, y: shadow.y)
                    .padding(Self.shadowRoom)
                    .mask { MonacoOutside(shape: shape, room: Self.shadowRoom).fill(style: FillStyle(eoFill: true)) }
                    .padding(-Self.shadowRoom)
            }
            if let depth, let edge = material.edge {
                shape.fill(edge).offset(y: depth)
            }
            fill
            if let light = material.light { MonacoLip(shape: shape, offset: 1).fill(light) }
            if let floor = material.floor { MonacoLip(shape: shape, offset: -1).fill(floor) }
            if let rim = material.rim { shape.strokeBorder(rim, lineWidth: 0.5) }
        }
        .accessibilityHidden(true)
    }

    @ViewBuilder private var fill: some View {
        if let base = material.base {
            if reduceTransparency {
                shape.fill(MonacoTheme.surfaceSunken)
            } else {
                if depth == nil { shape.fill(.ultraThinMaterial) }
                shape.fill(base)
                shape.fill(gradient)
            }
        } else if let height = material.height {
            shape.fill(material.fill.last?.color ?? .clear)
                .overlay(alignment: .top) { Rectangle().fill(gradient).frame(height: height) }
                .clipShape(shape)
        } else {
            shape.fill(gradient)
        }
    }

    private var gradient: LinearGradient {
        LinearGradient(stops: material.fill, startPoint: .top, endPoint: .bottom)
    }
}

private nonisolated struct MonacoLip<S: Shape>: Shape {
    let shape: S
    let offset: CGFloat

    func path(in rect: CGRect) -> Path {
        let path = shape.path(in: rect)
        return path.subtracting(path.offsetBy(dx: 0, dy: offset))
    }
}

private nonisolated struct MonacoOutside<S: Shape>: Shape {
    let shape: S
    let room: CGFloat

    func path(in rect: CGRect) -> Path {
        var path = Path(rect)
        path.addPath(shape.path(in: rect.insetBy(dx: room, dy: room)))
        return path
    }
}

struct MonacoOrbs: View {
    private struct Orb {
        let center: CGPoint
        let radius: CGFloat
        let drift: CGSize
        let speed: Double
        let phase: Double
    }

    private static let orbs = [
        Orb(
            center: CGPoint(x: 4.1, y: 2), radius: 0.92, drift: CGSize(width: 0.12, height: 0.3), speed: 0.24,
            phase: 0.4),
        Orb(
            center: CGPoint(x: 3.45, y: 1), radius: 0.3, drift: CGSize(width: 0.16, height: 0.12), speed: 0.3,
            phase: 2.1),
    ]
    private static let stillTime: Double = 3
    static let driftTime: Double = 5

    let openedAt: Date?
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var hasSettled = false

    static func time(at elapsed: Double) -> Double {
        let left = 1 - min(max(elapsed / driftTime, 0), 1)
        return stillTime - driftTime * left * left
    }

    var body: some View {
        GeometryReader { screen in
            TimelineView(.animation(minimumInterval: 1 / 15, paused: reduceMotion || hasSettled)) { timeline in
                let isStill = reduceMotion || hasSettled
                let time = isStill ? Self.stillTime : Self.time(at: openedAt.map(timeline.date.timeIntervalSince) ?? 0)
                Canvas { context, size in
                    for orb in Self.orbs { draw(orb, at: time, in: &context, unit: size.width / 4.02) }
                }
            }
            .mask {
                LinearGradient(
                    stops: [.init(color: .black, location: 0.4), .init(color: .clear, location: 1)],
                    startPoint: .top, endPoint: .bottom)
            }
            .frame(height: screen.size.height * 0.3)
        }
        .opacity(0.3)
        .accessibilityHidden(true)
        .task(id: openedAt) {
            guard let openedAt else { return }
            try? await Task.sleep(for: .seconds(Self.driftTime + openedAt.timeIntervalSinceNow))
            if !Task.isCancelled { hasSettled = true }
        }
    }

    private func draw(_ orb: Orb, at time: Double, in context: inout GraphicsContext, unit: CGFloat) {
        let x = (orb.center.x + orb.drift.width * sin(time * orb.speed * 1.3 + orb.phase)) * unit
        let y = (orb.center.y + orb.drift.height * sin(time * orb.speed + orb.phase * 1.7)) * unit
        let r = orb.radius * unit
        let circle = Path(ellipseIn: CGRect(x: x - r, y: y - r, width: 2 * r, height: 2 * r))
        let (amber, green, dark) = (MonacoTheme.orb[0], MonacoTheme.orb[1], MonacoTheme.orb[2])
        context.fill(circle, with: .color(dark))
        context.fill(
            circle,
            with: .linearGradient(
                Gradient(stops: [
                    .init(color: amber.opacity(0.85), location: 0), .init(color: amber.opacity(0.25), location: 0.35),
                    .init(color: green.opacity(0.3), location: 0.6), .init(color: green, location: 1),
                ]),
                startPoint: CGPoint(x: x + r * 0.75, y: y - r * 0.6),
                endPoint: CGPoint(x: x - r * 0.7, y: y + r * 0.7)))
    }
}
