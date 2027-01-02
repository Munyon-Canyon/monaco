import MonacoCore
import SwiftUI
import Testing

@testable import Monaco

@MainActor
struct ChatComposerMenuTests {
    @Test func listsGifPollThesisAndStockInOrder() {
        #expect(ChatComposerMenu.items(hasThesis: true) == [.gif, .poll, .thesis, .stock])
    }

    @Test func hidesTheThesisItemWithoutAThesis() {
        #expect(ChatComposerMenu.items(hasThesis: false) == [.gif, .poll, .stock])
    }

    @Test func hidesTheStockItemWithoutSearch() {
        #expect(ChatComposerMenu.items(hasThesis: false, hasStock: false) == [.gif, .poll])
    }
}
