import Foundation
import MonacoCore
import XCTest

final class OfflineCopyTests: XCTestCase {
    func testTheLineSaysHowOldTheScreenIs() {
        let now = Date(timeIntervalSince1970: 1_792_000_000)
        func detail(_ ago: TimeInterval) -> String {
            OfflineCopy.detail(loadedAt: now.addingTimeInterval(-ago), now: now)
        }
        XCTAssertEqual(OfflineCopy.detail(loadedAt: nil, now: now), "Check your connection")
        XCTAssertEqual(detail(20), "Showing the latest we have")
        XCTAssertEqual(detail(60), "Showing 1 minute ago")
        XCTAssertEqual(detail(20 * 60), "Showing 20 minutes ago")
        XCTAssertEqual(detail(3 * 3_600), "Showing 3 hours ago")
        XCTAssertEqual(detail(2 * 86_400), "Showing 2 days ago")
    }
}
