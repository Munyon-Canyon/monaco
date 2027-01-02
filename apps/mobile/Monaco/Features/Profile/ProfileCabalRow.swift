import MonacoCore
import SwiftUI

struct ProfileCabalRowView: View {
    enum Trailing: Equatable {
        case profit(micros: Int64, returnText: String?, note: StakeValueNote?)
        case text(String)
        case none
    }

    let cabalID: String
    let name: String
    let pictureURL: String?
    let subtitle: String
    let trailing: Trailing
    let showsWeek: Bool
    let isPrivate: Bool
    let identifier: String
    let isLast: Bool

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @ScaledMetric(relativeTo: .body) private var figureWidth: CGFloat = 84

    init(row: ProfileCabalRow.Member, isLast: Bool) {
        cabalID = row.id
        name = row.name
        pictureURL = row.pictureURL
        subtitle = row.subtitle
        if let micros = row.pnlMicros {
            trailing = .profit(micros: micros, returnText: row.returnText, note: row.note)
        } else {
            trailing = row.note.map { .text($0.text(now: .now)) } ?? .none
        }
        showsWeek = row.pnlMicros != nil
        isPrivate = true
        identifier = "profile-cabal-row-\(row.id)"
        self.isLast = isLast
    }

    init(userCabal row: UserCabalRow, isLast: Bool) {
        cabalID = row.id
        name = row.name
        pictureURL = row.pictureURL
        subtitle = row.subtitle
        trailing = row.ownership.map { .text("Owns \($0)") } ?? .none
        showsWeek = true
        isPrivate = false
        identifier = "user-profile-cabal-row-\(row.id)"
        self.isLast = isLast
    }

    init(invite: ProfileCabalRow.Invited, isLast: Bool) {
        cabalID = invite.cabalID
        name = invite.name
        pictureURL = invite.pictureURL
        subtitle = invite.subtitle
        trailing = .text("Invited")
        showsWeek = false
        isPrivate = false
        identifier = "profile-invite-row-\(invite.cabalID)"
        self.isLast = isLast
    }

    var body: some View {
        NavigationLink(value: AnyAppRoute(CabalRoute(id: cabalID))) {
            MonacoRow(title: name, subtitle: subtitle, isLast: isLast, isPrivate: isPrivate) {
                CabalMark(groupId: cabalID, name: name, size: .row, pictureUrl: pictureURL)
            } trailing: {
                HStack(spacing: MonacoTheme.Space.m) {
                    if showsWeek, !dynamicTypeSize.isAccessibilitySize { CabalWeekLine(cabalID: cabalID) }
                    figures.frame(
                        minWidth: showsWeek && !dynamicTypeSize.isAccessibilitySize ? figureWidth : nil,
                        alignment: .trailing)
                }
            }
        }
        .buttonStyle(.monacoRow)
        .accessibilityIdentifier(identifier)
    }

    @ViewBuilder private var figures: some View {
        switch trailing {
        case .profit(let micros, let returnText, let note):
            VStack(alignment: dynamicTypeSize.isAccessibilitySize ? .leading : .trailing, spacing: 0) {
                let figure = HomeFigureCopy.profit(micros: micros)
                let text = figure.whole + figure.cents
                Text(text)
                    .moneyFigure(.row)
                    .foregroundStyle(MonacoTheme.ink)
                    .accessibilityLabel(PnLSpeech.dollars(text))
                if let returnText { PercentText(percentReturn: returnText, style: .caption) }
                if let note { caption(note.text(now: .now)).accessibilityIdentifier("\(identifier)-note") }
            }
        case .text(let text):
            caption(text)
        case .none:
            EmptyView()
        }
    }

    private func caption(_ text: String) -> some View {
        Text(text)
            .font(MonacoTheme.Typo.caption)
            .foregroundStyle(MonacoTheme.secondaryText)
    }
}
