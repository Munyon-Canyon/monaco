import SwiftUI

struct CabalCover<Overlay: View>: View {
    enum Style: Equatable {
        case hero, heroTall, heroInset, scene, card, memberCard, art, banner, bannerLook, bannerTall, poster
        case thumb(CGFloat)
    }

    let cabalId: String
    let tint: MonacoTheme.CabalTint
    let pictureURL: URL?
    let style: Style
    private let overlay: Overlay
    private var chosenPicture: UIImage?

    @State private var loadedPicture: UIImage?
    @State private var pictureFailed = false
    @MonacoReduceTransparency private var reduceTransparency
    @Environment(\.displayScale) private var displayScale

    private static var heroHeight: CGFloat { 132 }
    private static var heroTallHeight: CGFloat { 160 }
    private static var lookHeight: CGFloat { 186 }

    init(
        cabalId: String,
        tint: MonacoTheme.CabalTint,
        pictureURL: URL?,
        style: Style,
        @ViewBuilder overlay: () -> Overlay
    ) {
        self.cabalId = cabalId
        self.tint = tint
        self.pictureURL = pictureURL
        self.style = style
        self.overlay = overlay()
    }

    func showing(_ picture: UIImage?) -> Self {
        var copy = self
        copy.chosenPicture = picture
        return copy
    }

    static func cornerRadius(for style: Style) -> CGFloat {
        switch style {
        case .hero, .heroTall, .heroInset, .scene, .card, .memberCard, .poster: return MonacoTheme.Radius.card
        case .art: return MonacoTheme.Radius.art
        case .banner, .bannerLook, .bannerTall: return 0
        case .thumb(let size): return size * MonacoTheme.Radius.squircleFraction
        }
    }

    static func overlay(for style: Style, reduceTransparency: Bool) -> Color? {
        switch style {
        case .thumb, .art, .heroInset, .scene, .banner, .bannerLook, .bannerTall, .poster: return nil
        case .hero, .heroTall, .card, .memberCard: break
        }
        return reduceTransparency ? MonacoTheme.coverOverlayReduced : MonacoTheme.coverOverlay
    }

    private var shape: RoundedRectangle {
        RoundedRectangle(cornerRadius: Self.cornerRadius(for: style), style: .continuous)
    }

    var body: some View {
        sized
            .background { layers.monacoPrivate() }
            .clipShape(shape)
            .mask { CabalCoverFade.mask(isTall: style == .bannerTall || style == .bannerLook) }
            .task(id: pictureURL) { await loadPicture() }
    }

    @ViewBuilder
    private var sized: some View {
        switch style {
        case .hero:
            clearBaseWithOverlay.frame(maxWidth: .infinity, minHeight: Self.heroHeight, alignment: .bottomLeading)
        case .heroTall:
            clearBaseWithOverlay.frame(maxWidth: .infinity, minHeight: Self.heroTallHeight, alignment: .bottomLeading)
        case .heroInset:
            clearBaseWithOverlay.frame(maxWidth: .infinity).frame(height: CabalPageMetrics.coverHeight)
        case .banner:
            clearBaseWithOverlay.frame(maxWidth: .infinity).frame(height: MonacoTheme.Size.banner)
        case .bannerLook:
            clearBaseWithOverlay.frame(maxWidth: .infinity).frame(height: Self.lookHeight)
        case .bannerTall:
            clearBaseWithOverlay.frame(maxWidth: .infinity).frame(height: MonacoTheme.Size.bannerTall)
        case .scene, .card, .memberCard, .poster:
            clearBaseWithOverlay.frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottomLeading)
        case .thumb(let size):
            Color.clear.frame(width: size, height: size)
        case .art:
            Color.clear
        }
    }

    private var clearBaseWithOverlay: some View {
        ZStack(alignment: .bottomLeading) {
            Color.clear
            overlay
        }
    }

    private var layers: some View {
        ZStack {
            tint.fill
            Color.clear.overlay {
                if let picture = chosenPicture ?? loadedPicture ?? cachedPicture {
                    Image(uiImage: picture)
                        .resizable()
                        .scaledToFill()
                } else if pictureURL == nil || pictureFailed {
                    Image(MonacoWorldScene.forSeed(cabalId).imageName)
                        .resizable()
                        .scaledToFill()
                }
            }
            .clipped()
            if let overlay = Self.overlay(for: style, reduceTransparency: reduceTransparency) {
                overlay
            }
            if style == .banner || style == .bannerLook { CabalCoverFade.top }
            if style == .poster { CabalCoverFade.poster }
            if style.drawsStroke {
                shape.strokeBorder(MonacoTheme.coverStroke, lineWidth: 1 / displayScale)
            }
        }
        .accessibilityHidden(true)
    }

    private var cachedPicture: UIImage? {
        pictureURL.flatMap { MonacoRemoteImageStore.avatars.cachedImage(for: $0) }
    }

    private func loadPicture() async {
        loadedPicture = nil
        pictureFailed = false
        guard let pictureURL else { return }
        let store = MonacoRemoteImageStore.avatars
        if let cached = store.cachedImage(for: pictureURL) {
            loadedPicture = cached
            return
        }
        let fetched = await store.image(for: pictureURL)
        guard !Task.isCancelled else { return }
        guard let fetched else {
            pictureFailed = true
            return
        }
        withAnimation(.easeOut(duration: 0.2)) { loadedPicture = fetched }
    }
}

extension CabalCover.Style {
    fileprivate var drawsStroke: Bool {
        switch self {
        case .thumb, .banner, .bannerLook, .bannerTall: false
        default: true
        }
    }
}

enum CabalCoverFade {
    static let topOpacity = 0.6
    static let topStop = 0.6
    static let tallStop = 0.62

    static var top: some View {
        LinearGradient(
            stops: [
                .init(color: MonacoTheme.canvas.opacity(topOpacity), location: 0),
                .init(color: .clear, location: topStop),
            ], startPoint: .top, endPoint: .bottom)
    }

    static var poster: some View {
        LinearGradient(
            stops: [
                .init(color: MonacoTheme.canvas.opacity(0.1), location: 0.2),
                .init(color: MonacoTheme.canvas.opacity(0.92), location: 1),
            ], startPoint: .top, endPoint: .bottom)
    }

    @ViewBuilder static func mask(isTall: Bool) -> some View {
        if isTall {
            LinearGradient(
                stops: [.init(color: .black, location: tallStop), .init(color: .clear, location: 1)],
                startPoint: .top, endPoint: .bottom)
        } else {
            Color.black
        }
    }
}

extension CabalCover where Overlay == EmptyView {
    init(cabalId: String, tint: MonacoTheme.CabalTint, pictureURL: URL?, style: Style) {
        self.init(cabalId: cabalId, tint: tint, pictureURL: pictureURL, style: style) { EmptyView() }
    }
}

struct CoverShareDisc: View {
    let cabalName: String
    var isBusy = false
    let action: () -> Void

    private static let diameter: CGFloat = 40
    private static let hit: CGFloat = 44
    private static let glyph: CGFloat = 17

    @Environment(\.displayScale) private var displayScale

    var body: some View {
        Button(action: action) {
            mark
                .frame(width: Self.diameter, height: Self.diameter)
                .background(MonacoTheme.onCoverGlass, in: Circle())
                .overlay { Circle().strokeBorder(MonacoTheme.onCoverGlassStroke, lineWidth: 1 / displayScale) }
                .frame(width: Self.hit, height: Self.hit)
                .contentShape(Circle())
        }
        .buttonStyle(.monacoPlain)
        .disabled(isBusy)
        .accessibilityLabel("Share \(cabalName)")
    }

    @ViewBuilder private var mark: some View {
        if isBusy {
            ProgressView().tint(MonacoTheme.onCover)
        } else {
            Image(monaco: .share)
                .font(.system(size: Self.glyph, weight: .medium))
                .foregroundStyle(MonacoTheme.onCover)
        }
    }
}
