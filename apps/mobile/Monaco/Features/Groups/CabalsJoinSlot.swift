import MonacoCore
import SwiftUI

enum CabalsJoinSlot: CabalsTabSection {
    static let isLive = true

    static func body(for context: Void) -> some View {
        CabalsHeaderSection()
    }
}

struct CabalsHeaderSection: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(\.accountRestricted) private var accountRestricted
    @State private var isAdding = false
    @State private var chosen: CabalsAddChoice?

    var body: some View {
        VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
            MonacoPageTitle(text: CabalsTab.title)
            Button {
                environment.navigator.open(DiscoverCabalsRoute(focusesSearch: true), in: .cabals)
            } label: {
                MonacoSearchField(placeholder: "Search cabals", text: .constant(""))
                    .allowsHitTesting(false)
                    .contentShape(Capsule())
            }
            .buttonStyle(.monacoPlain)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel("Search cabals")
            .accessibilityAddTraits(.isButton)
            .accessibilityIdentifier("cabals-search-button")
        }
        .padding(.horizontal, MonacoTheme.Space.gutter)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("cabals-header")
        .toolbar {
            if !accountRestricted {
                ToolbarItem(placement: .topBarTrailing) {
                    Button {
                        isAdding = true
                    } label: {
                        Image(monaco: .plus).monacoToolbarIcon()
                    }
                    .accessibilityLabel("Add a cabal")
                    .accessibilityIdentifier("cabals-new-button")
                }
            }
        }
        .sheet(isPresented: $isAdding, onDismiss: openChosen) {
            CabalsAddSheet { choice in
                chosen = choice
                isAdding = false
            }
        }
        #if DEBUG
        .task {
            if CabalsTabSampleData.matches(ProcessInfo.processInfo.arguments), CabalsTabSampleData.scenario == .fAdd {
                isAdding = true
            }
        }
        #endif
    }

    private func openChosen() {
        switch chosen {
        case .start: environment.navigator.open(CreateCabalRoute(), in: .cabals)
        case .join: environment.navigator.open(JoinCabalRoute(), in: .cabals)
        case nil: break
        }
        chosen = nil
    }
}

enum CabalsAddChoice {
    case start, join
}

private struct CabalsAddSheet: View {
    let choose: (CabalsAddChoice) -> Void

    var body: some View {
        VStack(spacing: MonacoTheme.Space.sm) {
            Text("Add a cabal")
                .font(MonacoTheme.Typo.title)
                .foregroundStyle(MonacoTheme.primaryText)
                .accessibilityAddTraits(.isHeader)
            Button("Start a cabal") { choose(.start) }
                .buttonStyle(.monacoPrimary)
                .accessibilityIdentifier("cabals-menu-start")
            Button("Join a cabal") { choose(.join) }
                .buttonStyle(.monacoSecondary)
                .accessibilityIdentifier("cabals-menu-join")
        }
        .padding(.horizontal, MonacoTheme.Space.l)
        .padding(.top, MonacoTheme.Space.l)
        .padding(.bottom, MonacoTheme.Space.m)
        .monacoFittedSheet(title: "Add a cabal", showsHeading: false)
    }
}
