import XCTest

extension XCUIElement {
    func slideToSend() {
        coordinate(withNormalizedOffset: CGVector(dx: 0.08, dy: 0.5))
            .press(forDuration: 0.1, thenDragTo: coordinate(withNormalizedOffset: CGVector(dx: 1, dy: 0.5)))
    }
}
