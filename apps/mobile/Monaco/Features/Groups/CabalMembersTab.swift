import MonacoAPI
import MonacoCore
import SwiftUI

enum CabalMembersSlot: CabalSection {
    static let isLive = true

    static func body(for _: CabalContext) -> some View {
        CabalMembersTab()
    }
}

struct CabalMembersTab: View {
    @Environment(\.cabalModel) private var cabalModel

    var body: some View {
        Group {
            if let cabal = cabalModel?.cabal {
                CabalMembersHost(cabal: cabal) { model in
                    CabalMembersTabBody(cabal: cabal, model: model)
                }
            } else if case .failed = cabalModel?.state {
                MonacoErrorRow(thing: "the members", identifier: "cabal-members-failed", inset: false) {
                    Task { await cabalModel?.load() }
                }
            } else {
                MonacoRowSkeleton(rows: 4, markShape: .circle, hasTrailing: true)
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("cabal-members")
    }
}

private struct CabalMembersTabBody: View {
    let cabal: Components.Schemas.Cabal
    let model: CabalMembersModel

    @Environment(AppEnvironment.self) private var environment
    @Environment(\.hostMainTab) private var hostMainTab
    @State private var showsInvite = false

    private var canInvite: Bool { !CabalClosedModel.isReadOnly(cabal.status) }

    var body: some View {
        let viewerID = environment.viewer?.userID
        VStack(alignment: .leading, spacing: 0) {
            header
                .padding(.horizontal, MonacoTheme.Space.gutter)
            CabalMembersList(model: model) {
                MonacoGroupedList {
                    ForEach(model.preview) { entry in
                        CabalMemberLink(
                            entry: entry, viewerID: viewerID,
                            subtitle: entry.row.role == .creator ? CabalMemberCopy.roleWord(entry.row) ?? "" : "",
                            chevron: true, isLast: entry.id == model.preview.last?.id, showsShare: false
                        )
                    }
                }
            }
            Button {
                environment.navigator.open(
                    MembersRoute(cabalID: cabal.id), in: hostMainTab ?? environment.navigator.selectedTab)
            } label: {
                MonacoLinkLabel(title: CabalMemberCopy.seeAll(cabal.memberCount))
            }
            .buttonStyle(.monacoPlain)
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .accessibilityIdentifier("cabal-members-see-all")
        }
        .sheet(isPresented: $showsInvite) { CabalInviteSheet(cabal: cabal) }
    }

    @ViewBuilder private var header: some View {
        if canInvite {
            MonacoSectionHeader("Members", trailing: "Invite", actionIdentifier: "cabal-members-invite") {
                showsInvite = true
            }
            .linkAction()
        } else {
            MonacoSectionHeader("Members")
        }
    }
}
