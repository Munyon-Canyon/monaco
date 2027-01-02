import MonacoAPI
import MonacoCore
import SwiftUI

struct ReplySheetQuote: View {
    let target: ReplyTarget

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    static func name(of item: Components.Schemas.FeedItem) -> String {
        FeedPostFacts(item, now: Date()).name
    }

    var body: some View {
        switch target {
        case .thread:
            EmptyView()
        case .comment(let row):
            quote(row.authorName, row.text, spoken: "\(row.authorName). \(row.text)")
        case .post(let item):
            let facts = FeedPostFacts(item, now: Date())
            let trade = facts.trade.map { [$0.title, $0.amount].compactMap { $0 }.joined(separator: " ") }
            quote(facts.name, facts.words ?? trade ?? "", spoken: facts.spoken)
        }
    }

    private func quote(_ name: String, _ text: String, spoken: String) -> some View {
        QuoteFrame(label: spoken) {
            (Text(name).font(MonacoTheme.Typo.subheadStrong).foregroundStyle(MonacoTheme.primaryText)
                + Text(" ") + Text(text).font(MonacoTheme.Typo.body).foregroundStyle(MonacoTheme.secondaryText))
                .lineLimit(dynamicTypeSize >= .xxxLarge ? nil : 1)
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
                .monacoPrivate()
        }
    }
}

private enum QuoteFrameMetrics {
    static let rule: CGFloat = 2
}

private struct QuoteFrame<Content: View>: View {
    let label: String
    @ViewBuilder let content: Content

    var body: some View {
        HStack(alignment: .top, spacing: MonacoTheme.Space.s) {
            Image(monaco: .replyArrow)
                .font(MonacoTheme.Typo.caption)
                .foregroundStyle(MonacoTheme.secondaryText)
            content
        }
        .padding(.leading, MonacoTheme.Space.s)
        .overlay(alignment: .leading) {
            Rectangle().fill(MonacoTheme.hairline).frame(width: QuoteFrameMetrics.rule)
        }
        .fixedSize(horizontal: false, vertical: true)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(label)
        .accessibilityRespondsToUserInteraction(false)
        .accessibilityIdentifier("reply-sheet-quote")
    }
}
