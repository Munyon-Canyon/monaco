import MonacoAPI
import MonacoCore
import SwiftUI

extension View {
    func proposeChooser(isPresented: Binding<Bool>, cabalID: String) -> some View {
        modifier(ProposeOpener(isPresented: isPresented, cabalID: cabalID))
    }
}

private struct ProposeOpener: ViewModifier {
    @Binding var isPresented: Bool
    let cabalID: String

    @Environment(AppEnvironment.self) private var environment
    @Environment(\.hostMainTab) private var hostMainTab

    func body(content: Content) -> some View {
        content.onChange(of: isPresented, initial: true) { _, presented in
            guard presented else { return }
            isPresented = false
            environment.navigator.open(
                ProposeRoute(cabalID: cabalID), in: hostMainTab ?? environment.navigator.selectedTab)
        }
    }
}

struct ProposeCabalSheet: View {
    var opensOnlyCabal = true
    let finish: (String?) -> Void

    @Environment(AppEnvironment.self) private var environment
    @State private var model: ProposeFromAssetModel?

    var body: some View {
        ScrollView { cabals }
            .scrollBounceBehavior(.basedOnSize)
            .monacoSheet(
                title: ProposeFlowCopy.chooseCabalTitle, titleIdentifier: "propose-start-sheet", detents: .votes,
                showsClose: true
            )
            .task { await load() }
    }

    @ViewBuilder private var cabals: some View {
        switch model?.state ?? .loading {
        case .idle, .loading:
            MonacoRowSkeleton(rows: 4, markShape: .tile, hasTrailing: false)
        case .failed:
            EmptyState.loadFailed(identifier: "propose-start-error") { Task { await load() } }
        case .loaded(let cabals) where cabals.isEmpty:
            ProposeNoCabal(isVotersOnly: model?.destination == .votersOnly) {
                finish(nil)
                environment.navigator.selectedTab = .cabals
            }
        case .loaded(let cabals):
            ProposeCabalList(cabals: cabals) { finish($0.id) }
        }
    }

    private func load() async {
        let model = self.model ?? ProposeFromAssetModel(api: environment.api)
        self.model = model
        await model.load(kind: .buy, symbol: "")
        if opensOnlyCabal, case .amount(let id) = model.destination { finish(id) }
    }
}
