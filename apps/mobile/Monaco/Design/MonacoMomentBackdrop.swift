import SwiftUI

struct MonacoDockFade: View {
    let height: CGFloat

    var body: some View {
        VStack(spacing: 0) {
            LinearGradient(
                colors: [MonacoTheme.canvas.opacity(0), MonacoTheme.canvas], startPoint: .top, endPoint: .bottom
            )
            .frame(height: height)
            MonacoTheme.canvas
        }
        .ignoresSafeArea()
        .accessibilityHidden(true)
    }
}

struct MonacoMomentBackdrop: View {
    private static let glow = [
        Gradient.Stop(color: Color(hex: 0x6B3F12), location: 0),
        Gradient.Stop(color: Color(hex: 0x1B2A1C), location: 0.45),
        Gradient.Stop(color: Color(hex: 0x0B130C), location: 1),
    ]
    private static let center = UnitPoint(x: 0.9, y: 0.08)
    private static let reach = CGSize(width: 2.2, height: 1.2)

    var body: some View {
        GeometryReader { geometry in
            EllipticalGradient(stops: Self.glow, center: .center, startRadiusFraction: 0, endRadiusFraction: 0.5)
                .frame(
                    width: geometry.size.width * Self.reach.width, height: geometry.size.height * Self.reach.height
                )
                .position(x: geometry.size.width * Self.center.x, y: geometry.size.height * Self.center.y)
            LinearGradient(
                stops: [
                    .init(color: MonacoTheme.canvas.opacity(0), location: 0.5),
                    .init(color: MonacoTheme.canvas, location: 0.9),
                ], startPoint: .top, endPoint: .bottom)
        }
        .background(Self.glow[2].color)
        .clipped()
        .ignoresSafeArea()
        .accessibilityHidden(true)
    }
}
