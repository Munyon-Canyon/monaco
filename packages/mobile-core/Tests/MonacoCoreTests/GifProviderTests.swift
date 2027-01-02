import Foundation
import MonacoCore
import XCTest

final class GifProviderTests: XCTestCase {
    func testSampleMediaStaysOffTheRealGiphyHosts() async throws {
        let page = try await SampleGifProvider().trending(offset: 0)

        for gif in page.items {
            for media in [gif.still, gif.preview, gif.original] {
                XCTAssertEqual(media.url.host, SampleGifProvider.host)
            }
        }
    }

    func testTheUnavailableProviderThrowsUnavailable() async {
        let provider = UnavailableGifProvider()

        await assertThrows(.unavailable) { _ = try await provider.trending(offset: 0) }
        await assertThrows(.unavailable) { _ = try await provider.search("rocket", offset: 0) }
    }

    private func assertThrows(
        _ expected: GifProviderError,
        _ body: () async throws -> Void,
        file: StaticString = #filePath,
        line: UInt = #line
    ) async {
        do {
            try await body()
            XCTFail("Expected \(expected)", file: file, line: line)
        } catch let error as GifProviderError {
            XCTAssertEqual(error, expected, file: file, line: line)
        } catch {
            XCTFail("Unexpected error \(error)", file: file, line: line)
        }
    }
}
