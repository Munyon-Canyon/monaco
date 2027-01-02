import SwiftUI

struct MonacoCoverWall: View {
    private struct Column: Identifiable {
        let id: Int
        let covers: [Int]
        let x: CGFloat
        let seconds: Double
        let isReversed: Bool
    }

    private static let columns = [
        Column(id: 0, covers: [1, 12, 14, 7, 20, 3, 10], x: -110, seconds: 120, isReversed: false),
        Column(id: 1, covers: [5, 9, 26, 25, 15, 18, 2], x: 135, seconds: 144, isReversed: true),
        Column(id: 2, covers: [16, 13, 21, 22, 11, 6, 8], x: 380, seconds: 120, isReversed: false),
    ]
    private static let frameWidth: CGFloat = 402
    private static let cover = CGSize(width: 230, height: 176)
    private static let top: CGFloat = -300
    private static let tilt = Angle.degrees(-14)
    private static let loop = CGFloat(7) * (cover.height + MonacoTheme.Space.s)

    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var hasDrifted = false

    var body: some View {
        GeometryReader { screen in
            ZStack(alignment: .topLeading) {
                ForEach(Self.columns) { column in
                    strip(column)
                        .offset(x: column.x + (screen.size.width - Self.frameWidth) / 2, y: Self.top)
                }
            }
            .frame(width: screen.size.width, height: screen.size.height, alignment: .topLeading)
            .overlay { shade(screen.size) }
            .clipped()
        }
        .background(MonacoTheme.canvas)
        .ignoresSafeArea()
        .accessibilityHidden(true)
        .onAppear { hasDrifted = !reduceMotion }
    }

    private func strip(_ column: Column) -> some View {
        VStack(spacing: MonacoTheme.Space.s) {
            ForEach(Array((column.covers + column.covers).enumerated()), id: \.offset) { _, cover in
                Image(MonacoWorldScene(index: cover - 1).imageName)
                    .resizable()
                    .scaledToFill()
                    .frame(width: Self.cover.width, height: Self.cover.height)
                    .clipShape(RoundedRectangle(cornerRadius: MonacoTheme.Radius.art, style: .continuous))
            }
        }
        .offset(y: hasDrifted != column.isReversed ? -Self.loop : 0)
        .animation(
            reduceMotion ? nil : .linear(duration: column.seconds).repeatForever(autoreverses: false),
            value: hasDrifted
        )
        .rotationEffect(Self.tilt)
    }

    private func shade(_ size: CGSize) -> some View {
        LinearGradient(
            stops: [
                .init(color: MonacoTheme.canvas.opacity(0.75), location: 0),
                .init(color: MonacoTheme.canvas.opacity(0), location: 0.13),
                .init(color: MonacoTheme.canvas.opacity(0), location: 0.69),
                .init(color: MonacoTheme.canvas, location: 0.87),
            ], startPoint: .top, endPoint: .bottom
        )
        .background {
            EllipticalGradient(
                colors: [MonacoTheme.canvas.opacity(0.82), MonacoTheme.canvas.opacity(0.28)],
                startRadiusFraction: 0, endRadiusFraction: 0.5 / 3
            )
            .frame(width: size.width * 7.2, height: size.height * 2.04)
        }
        .frame(width: size.width, height: size.height)
    }
}
