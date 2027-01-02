import MonacoAPI
import MonacoCore
import SwiftUI

extension EnvironmentValues {
    @Entry var cabalTabSelection: CabalTabSelection? = nil
    @Entry var cabalChatUnread: CabalChatUnreadModel? = nil
}

struct CabalTabsTop: PreferenceKey {
    static let defaultValue: CGFloat? = nil

    static func reduce(value: inout CGFloat?, nextValue: () -> CGFloat?) {
        value = nextValue() ?? value
    }
}

enum CabalPageMetrics {
    static let spacing = MonacoTheme.Space.sm
    static let tabsGap = MonacoTheme.Space.sm
    static let coverHeight = MonacoTheme.Size.banner
}

enum CabalTabsPin {
    static func isPinned(tab: CabalTab, tabsTop: CGFloat?, barBottom: CGFloat) -> Bool {
        if tab == .chat { return true }
        guard let tabsTop else { return false }
        return tabsTop <= barBottom
    }
}

enum CabalTabs: CabalSection {
    static let isLive = true

    static func sections(for tab: CabalTab) -> [any CabalSection.Type] {
        switch tab {
        case .portfolio:
            [
                CabalEmptySlot.self, CabalPotSlot.self, CabalActionsSlot.self, CabalProposalsSlot.self,
                CabalTreasuryTabSlot.self, CabalTradesSlot.self, CabalStartersSlot.self,
            ]
        case .chat: []
        case .about: [CabalMembersSlot.self, CabalRulesFactsSlot.self]
        }
    }

    static func body(for context: CabalContext) -> some View {
        CabalTabsLive(context: context)
    }
}

struct CabalTabBar: View {
    @Bindable var selection: CabalTabSelection
    var chatHasUnread = false
    var isReadOnly = false
    var identifierPrefix = "cabal-tab"

    var body: some View {
        MonacoUnderlineTabs(
            CabalTab.shown(isReadOnly: isReadOnly), selection: $selection.tab,
            dot: { $0 == .chat && chatHasUnread },
            identifier: { "\(identifierPrefix)-\($0.rawValue)" },
            label: { $0.title }
        )
    }
}

private struct CabalTabsLive: View {
    let context: CabalContext

    @Environment(\.cabalTabSelection) private var shared
    @Environment(\.cabalModel) private var cabalModel
    @Environment(\.cabalChatUnread) private var unread
    @State private var local = CabalTabSelection()

    var body: some View {
        let selection = shared ?? local
        let cabal = cabalModel?.cabal
        let isActiveMember = cabal.map { $0.me != nil && !CabalClosedModel.isReadOnly($0.status) } ?? false
        let isReadOnly = cabal.map { CabalClosedModel.isReadOnly($0.status) } ?? false
        let chatHasUnread = selection.tab != .chat && isActiveMember && (unread?.hasUnread ?? false)
        VStack(alignment: .leading, spacing: CabalPageMetrics.tabsGap) {
            CabalSetupReader { setup in
                if !(CabalSetup.isBare(setup) && setup?.isAlone == true && selection.tab == .portfolio) {
                    CabalTabBar(selection: selection, chatHasUnread: chatHasUnread, isReadOnly: isReadOnly)
                }
            }
            .background {
                GeometryReader { proxy in
                    Color.clear.preference(key: CabalTabsTop.self, value: proxy.frame(in: .global).minY)
                }
            }
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("cabal-tabs")
            SectionStackLayout(spacing: CabalPageMetrics.spacing) {
                ForEach(Array(CabalTabs.sections(for: selection.tab).enumerated()), id: \.offset) { _, section in
                    AnyView(section.body(for: context))
                }
            }
            .id(selection.tab)
        }
        .onChange(of: isReadOnly, initial: true) { _, readOnly in
            if readOnly && selection.tab == .chat { selection.tab = .default }
        }
        .onChange(of: selection.tab) { _, tab in
            if tab == .chat { unread?.markRead() }
        }
    }
}
