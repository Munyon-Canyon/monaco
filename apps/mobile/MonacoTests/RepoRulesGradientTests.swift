import Foundation
import Testing

struct RepoRulesGradientTests {
    @Test
    func onlyTheDesignFolderDrawsAGradient() throws {
        let sources = try Self.sources()
        #expect(sources.count > 100, "scanned \(sources.count) files")
        let flagged = sources.filter { !$0.0.contains("/apps/mobile/Monaco/Design/") }.flatMap { path, source in
            GradientRule.violations(in: source).map { "\(path):\($0)" }
        }
        #expect(flagged.isEmpty, "a gradient belongs in a material or part under Design/: \(flagged)")
    }

    @Test
    func theRuleFlagsEveryGradientForm() {
        for source in [
            "LinearGradient(colors: [], startPoint: .top, endPoint: .bottom)",
            "RadialGradient(colors: [], center: .center, startRadius: 0, endRadius: 1)",
            "AngularGradient(colors: [], center: .center)",
            "EllipticalGradient(colors: [])",
            "MeshGradient(width: 2, height: 2, points: [], colors: [])",
            "context.fill(path, with: .linearGradient(gradient, startPoint: a, endPoint: b))",
            "let g = Gradient(colors: [])",
        ] {
            #expect(GradientRule.violations(in: source) == [1], "missed: \(source)")
        }
    }

    @Test
    func theRulePassesFlatColour() {
        #expect(GradientRule.violations(in: "Color.clear.overlay { MonacoTheme.coverOverlay }\n// no gradient") == [])
    }

    private static func sources() throws -> [(String, String)] {
        let repo = try RepoRulesTests.mobileRoot().deletingLastPathComponent().deletingLastPathComponent()
        let roots = [repo.appending(path: "apps/mobile/Monaco"), repo.appending(path: "packages/mobile-core/Sources")]
        return try roots.flatMap { root -> [(String, String)] in
            let files = try #require(FileManager.default.enumerator(at: root, includingPropertiesForKeys: nil))
            return try files.compactMap { $0 as? URL }.filter { $0.pathExtension == "swift" }.map { url in
                (url.standardizedFileURL.path, try String(contentsOf: url, encoding: .utf8))
            }
        }
    }
}

enum GradientRule {
    static func violations(in source: String) -> [Int] {
        let pattern = #"(Linear|Radial|Angular|Elliptical|Mesh)Gradient|\.linearGradient\(|\bGradient\("#
        return source.split(separator: "\n", omittingEmptySubsequences: false).enumerated().compactMap { index, line in
            line.range(of: pattern, options: .regularExpression) == nil ? nil : index + 1
        }
    }
}
