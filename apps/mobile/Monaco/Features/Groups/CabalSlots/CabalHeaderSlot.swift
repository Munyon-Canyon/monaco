import MonacoAPI
import MonacoCore
import PhotosUI
import SwiftUI

enum CabalHeaderSlot: CabalSection {
    static let isLive = true

    static func body(for context: CabalContext) -> some View {
        CabalHeader()
    }

    static func canChangePicture(_ cabal: Components.Schemas.Cabal) -> Bool {
        cabal.me?.role == "creator"
    }
}

struct CabalHeaderNameBottom: PreferenceKey {
    static let defaultValue: CGFloat? = nil

    static func reduce(value: inout CGFloat?, nextValue: () -> CGFloat?) {
        value = nextValue() ?? value
    }
}

enum CabalHeaderTitle {
    static func isShown(nameBottom: CGFloat?, barBottom: CGFloat) -> Bool {
        guard let nameBottom else { return false }
        return nameBottom <= barBottom
    }
}

enum CabalBannerMetrics {
    static let crest = MonacoTheme.Size.crest
    static let crestRadius: CGFloat = 20
    static let crestRing: CGFloat = 4
    static let crestOverlap: CGFloat = 48
    static let tallNameOverlap: CGFloat = 44
}

enum CabalHeroMetrics {
    static let nameInset: CGFloat = 20
    static let bottomInset: CGFloat = 54
    static let skeletonHeight: CGFloat = 132
    static let tallSkeletonHeight: CGFloat = 160
    static let discLeading: CGFloat = 10
    static let discBottom: CGFloat = 8
}

private struct CabalHeader: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @Environment(\.cabalRetry) private var retry
    @Environment(\.cabalModel) private var model
    @Environment(\.cabalEmptyModel) private var emptyModel
    @Environment(\.cabalTabSelection) private var selection
    @Environment(\.cabalBarTop) private var barTop

    var body: some View {
        content
            .onChange(of: model?.failureTick) { _, _ in
                guard model?.cabal != nil, let error = model?.lastError else { return }
                toasts.show(error)
            }
    }

    @ViewBuilder private var content: some View {
        switch model?.state ?? .loading {
        case .idle, .loading:
            CabalHeaderSkeleton(barTop: barTop)
        case .failed:
            MonacoErrorRow(thing: "this cabal", identifier: "cabal-header-failed", inset: false) {
                if let again = retry.retry { again() } else { Task { await model?.load() } }
            }
            .padding(.horizontal, MonacoTheme.Space.gutter)
        case .loaded(let cabal):
            CabalSetupReader { setup in
                if emptyModel?.isSettled == false && cabal.openProposalCount == 0 {
                    CabalHeaderSkeleton(barTop: barTop)
                } else {
                    let isTall = CabalSetup.isBare(setup) && selection?.tab != .about && selection?.tab != .chat
                    VStack(alignment: isTall ? .center : .leading, spacing: 0) {
                        CabalHeroCover(
                            cabal: cabal, style: isTall ? .bannerTall : .banner,
                            pictureWriter: LiveCabalPictureWriter(api: environment.api),
                            pictureResult: { toast in
                                toasts.current = toast
                                guard toast.isSuccess else { return }
                                Task { await model?.load() }
                            }
                        )
                        .padding(.top, -barTop)
                        if isTall {
                            CabalTallName(cabal: cabal)
                        } else {
                            CabalIdentityRow(cabal: cabal)
                                .padding(.horizontal, MonacoTheme.Space.gutter)
                        }
                    }
                }
            }
        }
    }
}

private struct CabalHeaderSkeleton: View {
    let barTop: CGFloat

    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
            SkeletonBlock(height: MonacoTheme.Size.banner, radius: 0)
                .padding(.top, -barTop)
            VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
                SkeletonBlock(
                    width: CabalBannerMetrics.crest, height: CabalBannerMetrics.crest,
                    radius: CabalBannerMetrics.crestRadius
                )
                .padding(.top, -CabalBannerMetrics.crestOverlap)
                Text(" ").font(MonacoTheme.Typo.title2).skeletonBar(width: 200)
                Text(" ").font(MonacoTheme.Typo.subhead).skeletonBar(width: 90)
            }
            .padding(.horizontal, MonacoTheme.Space.gutter)
        }
        .accessibilityElement()
        .accessibilityLabel("Loading this cabal")
        .accessibilityIdentifier("cabal-header-loading")
    }
}

private struct CabalTallName: View {
    let cabal: Components.Schemas.Cabal

    var body: some View {
        Text(cabal.name)
            .font(MonacoTheme.Typo.display)
            .foregroundStyle(MonacoTheme.primaryText)
            .multilineTextAlignment(.center)
            .fixedSize(horizontal: false, vertical: true)
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .padding(.top, -CabalBannerMetrics.tallNameOverlap)
            .accessibilityAddTraits(.isHeader)
            .accessibilityIdentifier("cabal-header-name")
            .background {
                GeometryReader { proxy in
                    Color.clear.preference(key: CabalHeaderNameBottom.self, value: proxy.frame(in: .global).maxY)
                }
            }
    }
}

private struct CabalIdentityRow: View {
    let cabal: Components.Schemas.Cabal

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
            CabalMark(
                groupId: cabal.id, name: cabal.name, size: CabalBannerMetrics.crest, pictureUrl: cabal.pictureUrl,
                accessibilityLabel: "Picture of \(cabal.name)"
            )
            .padding(CabalBannerMetrics.crestRing)
            .background(
                MonacoTheme.canvas,
                in: RoundedRectangle(
                    cornerRadius: CabalBannerMetrics.crestRadius + CabalBannerMetrics.crestRing, style: .continuous)
            )
            .padding(.leading, -CabalBannerMetrics.crestRing)
            .padding(.top, -CabalBannerMetrics.crestOverlap - CabalBannerMetrics.crestRing)
            .padding(.bottom, MonacoTheme.Space.xs)
            Text(cabal.name)
                .font(MonacoTheme.Typo.title2)
                .foregroundStyle(MonacoTheme.primaryText)
                .lineLimit(dynamicTypeSize.isAccessibilitySize ? 3 : 2)
                .truncationMode(.tail)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityAddTraits(.isHeader)
                .accessibilityIdentifier("cabal-header-name")
                .background {
                    GeometryReader { proxy in
                        Color.clear.preference(key: CabalHeaderNameBottom.self, value: proxy.frame(in: .global).maxY)
                    }
                }
            Text(CabalCopy.memberCount(cabal.memberCount))
                .font(MonacoTheme.Typo.subhead)
                .foregroundStyle(MonacoTheme.secondaryText)
                .accessibilityIdentifier("cabal-member-count")
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

struct CabalHeroCover: View {
    let cabal: Components.Schemas.Cabal
    var style: CabalCover<EmptyView>.Style?
    var subtitle: String?
    var tall = false
    var inset = false
    var pictureWriter: (any CabalPictureWriting)?
    var share: (() -> Void)?
    var shareBusy = false
    var pictureResult: (MonacoToast) -> Void = { _ in }

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @StateObject private var editor: CabalPictureEditor
    @State private var selection: PhotosPickerItem?
    @State private var confirmingRemoval = false

    init(
        cabal: Components.Schemas.Cabal,
        style: CabalCover<EmptyView>.Style? = nil,
        subtitle: String? = nil,
        tall: Bool = false,
        inset: Bool = false,
        pictureWriter: (any CabalPictureWriting)? = nil,
        share: (() -> Void)? = nil,
        shareBusy: Bool = false,
        pictureResult: @escaping (MonacoToast) -> Void = { _ in }
    ) {
        self.cabal = cabal
        self.style = style
        self.subtitle = subtitle
        self.tall = tall
        self.inset = inset
        self.pictureWriter = pictureWriter
        self.share = share
        self.shareBusy = shareBusy
        self.pictureResult = pictureResult
        _editor = StateObject(
            wrappedValue: CabalPictureEditor(
                groupId: cabal.id, pictureUrl: cabal.pictureUrl, writer: pictureWriter ?? NoPictureWriter()))
    }

    private var canChangePicture: Bool { pictureWriter != nil && CabalHeaderSlot.canChangePicture(cabal) }

    var body: some View {
        cover
            .overlay { if canChangePicture { picker } }
            .overlay(alignment: .bottomLeading) { if let share { disc(share) } }
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("cabal-header")
            .onChange(of: cabal.pictureUrl) { _, refreshed in editor.adoptFromRefresh(refreshed) }
            .onChange(of: selection) { _, item in
                guard let item else { return }
                Task {
                    pictureResult(await editor.upload(item))
                    selection = nil
                }
            }
            .confirmationDialog(
                "Remove the cabal picture?", isPresented: $confirmingRemoval, titleVisibility: .visible
            ) {
                Button("Remove picture", role: .destructive) {
                    Task { pictureResult(await editor.remove()) }
                }
                .accessibilityIdentifier("cabal-picture-remove-confirm")
            }
    }

    @ViewBuilder private var cover: some View {
        if let style {
            CabalCover(
                cabalId: cabal.id, tint: .forGroupId(cabal.id), pictureURL: CabalMark.resolvedURL(editor.pictureUrl),
                style: style)
        } else {
            styledCover
        }
    }

    private var styledCover: some View {
        CabalCover(
            cabalId: cabal.id, tint: .forGroupId(cabal.id), pictureURL: CabalMark.resolvedURL(editor.pictureUrl),
            style: inset ? .heroInset : (tall ? .heroTall : .hero)
        ) {
            if inset {
                EmptyView()
            } else {
                nameOverlay
            }
        }
    }

    private var nameOverlay: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.xs) {
            Text(cabal.name)
                .font(MonacoTheme.Typo.title)
                .foregroundStyle(MonacoTheme.onCover)
                .lineLimit(dynamicTypeSize.isAccessibilitySize ? 3 : 1)
                .truncationMode(.tail)
                .accessibilityAddTraits(.isHeader)
                .accessibilityIdentifier("cabal-header-name")
            Text(subtitle ?? CabalCopy.memberCount(cabal.memberCount))
                .font(MonacoTheme.Typo.caption)
                .foregroundStyle(MonacoTheme.onCoverMuted)
                .accessibilityIdentifier("cabal-member-count")
        }
        .padding(.horizontal, CabalHeroMetrics.nameInset)
        .padding(.top, CabalHeroMetrics.nameInset)
        .padding(.bottom, share == nil ? CabalHeroMetrics.nameInset : CabalHeroMetrics.bottomInset)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var picker: some View {
        PhotosPicker(selection: $selection, matching: .images, photoLibrary: .shared()) {
            Color.clear.contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(editor.isWorking)
        .accessibilityLabel(editor.pictureUrl == nil ? "Add cabal picture" : "Change cabal picture")
        .accessibilityHint("Opens your photo library")
        .accessibilityIdentifier("cabal-header-picture")
        .contextMenu {
            if editor.pictureUrl != nil {
                Button(role: .destructive) {
                    confirmingRemoval = true
                } label: {
                    Label("Remove picture", systemImage: MonacoIcon.trash.symbol)
                }
                .accessibilityIdentifier("cabal-picture-remove")
            }
        }
    }

    private func disc(_ action: @escaping () -> Void) -> some View {
        CoverShareDisc(cabalName: cabal.name, isBusy: shareBusy, action: action)
            .padding(.leading, CabalHeroMetrics.discLeading)
            .padding(.bottom, CabalHeroMetrics.discBottom)
            .accessibilityLabel("Share cabal")
            .accessibilityIdentifier("cabal-hero-share")
    }
}

@MainActor
private struct NoPictureWriter: CabalPictureWriting {
    func uploadPicture(groupId: String, imageData: Data, mimeType: String) async throws -> String? { nil }
    func removePicture(groupId: String) async throws -> String? { nil }
}
