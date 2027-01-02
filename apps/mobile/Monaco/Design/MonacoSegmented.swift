import SwiftUI

enum MonacoSegmentedMetrics {
    static let inset: CGFloat = 4
    static let spacing: CGFloat = 0
    static let minHeight = MonacoTheme.Size.segment + 2 * inset
    static let stackedOptionLimit = 3
}

struct MonacoSegmentedLayout: Equatable {
    let minHeight: CGFloat

    static let standard = MonacoSegmentedLayout(minHeight: MonacoSegmentedMetrics.minHeight)
}

struct MonacoSegmented<T: Hashable>: View {
    private let options: [T]
    @Binding private var selection: T
    private let layout: MonacoSegmentedLayout
    private let label: (T) -> String
    private let accessibilityName: ((T) -> String)?
    private let identifier: ((T) -> String)?

    @Namespace private var thumb
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    init(
        _ options: [T], selection: Binding<T>, layout: MonacoSegmentedLayout = .standard,
        accessibilityName: ((T) -> String)? = nil, identifier: ((T) -> String)? = nil,
        label: @escaping (T) -> String
    ) {
        self.options = options
        _selection = selection
        self.layout = layout
        self.label = label
        self.accessibilityName = accessibilityName
        self.identifier = identifier
    }

    var body: some View {
        segments
            .padding(MonacoSegmentedMetrics.inset)
            .frame(maxWidth: .infinity, minHeight: layout.minHeight)
            .monacoCarved(in: RoundedRectangle(cornerRadius: MonacoTheme.Radius.card, style: .continuous))
    }

    @ViewBuilder private var segments: some View {
        if dynamicTypeSize >= .xxLarge {
            ViewThatFits(in: .horizontal) {
                HStack(spacing: MonacoSegmentedMetrics.spacing) { segmentViews(keepsWidth: true) }
                if options.count > MonacoSegmentedMetrics.stackedOptionLimit {
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: MonacoSegmentedMetrics.spacing) { segmentViews(keepsWidth: true) }
                    }
                } else {
                    VStack(spacing: MonacoSegmentedMetrics.spacing) { segmentViews(keepsWidth: false) }
                }
            }
        } else {
            HStack(spacing: MonacoSegmentedMetrics.spacing) { segmentViews(keepsWidth: false) }
        }
    }

    private func segmentViews(keepsWidth: Bool) -> some View {
        ForEach(options, id: \.self) { option in
            segment(option, keepsWidth: keepsWidth)
        }
    }

    private func segment(_ option: T, keepsWidth: Bool) -> some View {
        let isSelected = option == selection
        return Button {
            guard option != selection else { return }
            Haptics.selection()
            withAnimation(reduceMotion ? nil : .spring(response: 0.3, dampingFraction: 0.85)) {
                selection = option
            }
        } label: {
            Text(label(option))
                .font(MonacoTheme.Typo.subheadStrong)
                .lineLimit(dynamicTypeSize.isAccessibilitySize ? 2 : 1)
                .minimumScaleFactor(0.8)
                .multilineTextAlignment(.center)
                .fixedSize(horizontal: keepsWidth, vertical: false)
                .foregroundStyle(isSelected ? MonacoTheme.primaryText : MonacoTheme.controlText)
                .padding(.horizontal, MonacoTheme.Space.sm)
                .padding(.vertical, MonacoTheme.Space.xs)
                .frame(maxWidth: .infinity, minHeight: layout.minHeight - 2 * MonacoSegmentedMetrics.inset)
                .background {
                    if isSelected {
                        MonacoLens().matchedGeometryEffect(id: "thumb", in: thumb)
                    }
                }
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(accessibilityName?(option) ?? label(option))
        .accessibilityAddTraits(isSelected ? [.isSelected] : [])
        .segmentIdentifier(identifier?(option))
    }
}

extension View {
    @ViewBuilder
    fileprivate func segmentIdentifier(_ identifier: String?) -> some View {
        if let identifier {
            accessibilityIdentifier(identifier)
        } else {
            self
        }
    }
}
