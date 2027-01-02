import Foundation
import XCTest

struct RepoRule: Sendable {
    let name: String
    let roots: [String]
    let pattern: String
    let message: String
    let failing: [String]
    let passing: [String]
    var requiredLiteral: String?
    var skipsPreviewBlocks = false
    var scan: (@Sendable (_ text: NSString) throws -> [Int])?
    var applies: @Sendable (_ path: String, _ contents: NSString) -> Bool = { _, _ in true }
    private let regex = RuleRegex()

    func matches(in text: NSString) throws -> Int {
        if let requiredLiteral, text.range(of: requiredLiteral, options: .literal).location == NSNotFound { return 0 }
        if let scan { return try scan(text).count }
        let subject = skipsPreviewBlocks ? PreviewBlockStripping.apply(text) : text
        let regex = try regex.for(pattern: pattern)
        return regex.numberOfMatches(in: subject as String, range: NSRange(location: 0, length: subject.length))
    }
}

private final class RuleRegex: @unchecked Sendable {
    private let lock = NSLock()
    private var value: NSRegularExpression?

    func `for`(pattern: String) throws -> NSRegularExpression {
        lock.lock()
        defer { lock.unlock() }
        if let value { return value }
        let value = try NSRegularExpression(pattern: pattern)
        self.value = value
        return value
    }
}

enum PreviewBlockStripping {
    static func apply(_ text: NSString) -> NSString {
        guard text.range(of: "#Preview", options: .literal).location != NSNotFound else { return text }
        return apply(text as String) as NSString
    }

    static func apply(_ text: String) -> String {
        var result = ""
        var index = text.startIndex
        while let start = text[index...].firstRange(of: "#Preview")?.lowerBound {
            result += text[index..<start]
            if let end = previewEnd(in: text, from: start) {
                index = end
            } else {
                result.append(text[start])
                index = text.index(after: start)
            }
        }
        return result + text[index...]
    }

    private static func previewEnd(in text: String, from index: String.Index) -> String.Index? {
        guard let open = text[index...].firstIndex(of: "{") else { return nil }
        var depth = 0
        var cursor = open
        while cursor < text.endIndex {
            let character = text[cursor]
            if character == "{" { depth += 1 }
            if character == "}" {
                depth -= 1
                if depth == 0 { return text.index(after: cursor) }
            }
            cursor = text.index(after: cursor)
        }
        return text.endIndex
    }
}

enum RepoRules {
    static let base58 = "(?<![1-9A-HJ-NP-Za-km-z])[1-9A-HJ-NP-Za-km-z]{32,44}(?![1-9A-HJ-NP-Za-km-z])"
    static let fakeMint = "7xKXtg2CW87d97TXJSDpbD5jBkheTqA83TZRuJosgAsU"
    static let productCode = ["apps/mobile/Monaco", "packages/mobile-core/Sources"]
    static let testCode = ["apps/mobile/MonacoTests", "packages/mobile-core/Tests"]

    static let all: [RepoRule] = [
        RepoRule(
            name: "copy",
            roots: productCode,
            pattern:
                #"(?:\b(?:Text|Button|Label|ToastCopy|MonacoToast)\(|\.navigationTitle\(|\bString\(localized:)\s*(?:\w+:\s*)?"#
                + #""[^"\n]*(?:(?i:xstock)|(?i:\bclub\b)|(?i:\bgroup\b)|(?i:\bchannel\b)|Could not|"#
                + #"\S\s(?:Followers|Following)\b|"# + base58 + #")[^"\n]*""#,
            message: "User-facing copy says cabal (never club, group or channel) and Couldn't, in sentence case.",
            failing: [
                #"Text("Join the club")"#,
                #"Text("xStock")"#,
                #"Button("Leave group") {"#,
                #".navigationTitle("Buy XSTOCK")"#,
                #"Label(title: "Mint \#(fakeMint)")"#,
                #"Text("\#(fakeMint)")"#,
                #"MonacoToast(message: "Group funded")"#,
            ],
            passing: [
                #"Text("Join the cabal")"#,
                #"Text("Groups of stocks")"#,
                #"Text(verbatim: address)"#,
                #"let group = "Join the club""#,
            ]
        ),
        RepoRule(
            name: "print",
            roots: productCode,
            pattern: #"\bprint\("#,
            message: "No print( in app code, #if DEBUG included. Use Logger.",
            failing: [#"print("hi")"#, #"Swift.print(value)"#],
            passing: [#"logger.info("hi")"#, "let digest = fingerprint(of: request)"]
        ),
        RepoRule(
            name: "test-sleep",
            roots: testCode,
            pattern: #"\b"# + "Task" + #"\."# + "sleep" + #"\b|\b"# + "async" + "After"
                + #"\b|\b"# + "wait" + #"\("# + "for:",
            message: "Tests wait on a signal or an injected clock, never on wall time.",
            failing: [
                "try await " + "Task." + "sleep" + "(for: .milliseconds(10))",
                "DispatchQueue.main." + "async" + "After" + "(deadline: .now() + 1) {",
                "wait" + "(for" + ": [expectation], timeout: 1)",
            ],
            passing: ["await clock.advance(by: .seconds(1))", "await fulfillment(of: [expectation])"]
        ),
        RepoRule(
            name: "toast-copy",
            roots: productCode,
            pattern: #""[^"\n]*(?:(?i:xstock)|(?i:\bclub\b)|(?i:\bgroup\b)|"# + base58 + #")[^"\n]*""#,
            message: "Toast copy says cabal, never club or group, and shows no xStock branding or raw address.",
            failing: [
                #""Group funded""#,
                #""\#(fakeMint)""#,
            ],
            passing: [
                #""Cabal funded""#
            ],
            applies: { path, _ in (path as NSString).lastPathComponent == "ToastCopy.swift" }
        ),
        RepoRule(
            name: "fixture-address",
            roots: ["packages/mobile-core/Sources/MonacoAPI/Fixtures"],
            pattern: #""[^"\n]*"# + base58 + #"[^"\n]*""#,
            message: "Fixtures use placeholders, never a base58 address.",
            failing: [
                #""\#(fakeMint)""#,
                #"let mint = "\#(fakeMint)""#,
            ],
            passing: [
                #""USDC""#,
                "let mint = placeholder",
            ]
        ),
        RepoRule(
            name: "wall-clock",
            roots: ["packages/mobile-core/Sources/MonacoCore"],
            pattern: #"\bDate\(\)|\bDate\.now\b|\bContinuousClock\(\)|\bContinuousClock\.now\b"#,
            message: "MonacoCore takes an injected clock. Date() and ContinuousClock() stay in *Clock.swift.",
            failing: [
                "let now = Date()",
                "let now = Date.now",
                "let clock = ContinuousClock()",
                "let now = ContinuousClock.now",
            ],
            passing: [
                "let now = clock.now",
                "let now = myDate.now",
            ],
            applies: { path, _ in !(path as NSString).lastPathComponent.hasSuffix("Clock.swift") }
        ),
        RepoRule(
            name: "float-money",
            roots: productCode,
            pattern: #"\bDouble\(|\bDecimal\("#,
            message: "Money is integer micros until a formatter renders it.",
            failing: [
                "let amount = Double(micros)",
                "let amount = Decimal(1)",
            ],
            passing: [
                "let amount = Int(micros)",
                "let cents = micros / 100",
            ],
            applies: { path, contents in
                let inDomain = path.range(of: #"Sources/MonacoCore/[^/]+/"#, options: .regularExpression) != nil
                let networking = path.contains("Sources/MonacoCore/Networking/")
                let micros = contents.range(of: "micros", options: .caseInsensitive).location != NSNotFound
                return (inDomain && !networking) || micros
            }
        ),
        RepoRule(
            name: "urlsession",
            roots: productCode,
            pattern: #"\bURLSession\b"#,
            message: "URLSession stays in MonacoAPI. The app uses the Monaco client.",
            failing: ["let session = URLSession.shared"],
            passing: ["let request = URLRequest(url: url)", "URLSessionConfiguration.default"],
            applies: { path, _ in !path.hasPrefix("packages/mobile-core/Sources/MonacoAPI/") }
        ),
        RepoRule(
            name: "unchecked-sendable",
            roots: ["apps/mobile", "packages/mobile-core"],
            pattern: #"@unchecked\s+Sendable"#,
            message: "New @unchecked Sendable needs a reason that already has a row, and the row only shrinks.",
            failing: ["final class Box: @unchecked Sendable {"],
            passing: ["final class Box: Sendable {"]
        ),
        RepoRule(
            name: "nonisolated-unsafe",
            roots: ["apps/mobile", "packages/mobile-core"],
            pattern: #"nonisolated\s*\(\s*unsafe\s*\)"#,
            message: "New nonisolated(unsafe) needs a reason that already has a row, and the row only shrinks.",
            failing: ["nonisolated(unsafe) var cache: [URL: Data] = [:]"],
            passing: ["nonisolated var cache: [URL: Data] = [:]"]
        ),
        RepoRule(
            name: "lint-directive",
            roots: ["apps/mobile", "packages/mobile-core"],
            pattern: #"swiftlint:|swift-format-ignore"#,
            message: "A lint directive would hide no_comments. Name the thing instead.",
            failing: [
                "// swiftlint:disable no_comments",
                "// swift-format-ignore",
            ],
            passing: [
                "let ruleName = swiftlint",
                "func ignore() {}",
            ]
        ),
        RepoRule(
            name: "observable-object",
            roots: productCode,
            pattern: #"\bObservableObject\b|@Published\b"#,
            message: "Screen state is an @Observable model. ObservableObject and @Published only shrink.",
            failing: [
                "final class Foo: ObservableObject {",
                "@Published var name = \"\"",
            ],
            passing: [
                "@Observable final class Foo {",
                "var name = \"\"",
            ]
        ),
        RepoRule(
            name: "external-host",
            roots: productCode,
            pattern: #""[^"\n]*(?:jup\.ag|api\.xstocks\.fi|pyth\.network|solana\.com)[^"\n]*""#,
            message: "The app talks to the Monaco API only. Explorer links stay on solscan.io.",
            failing: [
                #"let url = "https://lite-api.jup.ag/swap/v1/quote""#,
                #"let url = "https://api.xstocks.fi/v1/assets""#,
                #"let url = "https://hermes.pyth.network/v2/updates""#,
                #"let url = "https://api.mainnet-beta.solana.com""#,
            ],
            passing: [
                #"let url = "https://solscan.io/tx/abc""#,
                #"let url = "https://api.monaco.app/v1/cabals""#,
            ]
        ),
        RepoRule(
            name: "raw-color",
            roots: ["apps/mobile/Monaco"],
            pattern: #"Color\((hex|red):"#,
            message: "Colours are MonacoTheme tokens. Raw colour literals stay in Design/.",
            failing: [
                "let accent = Color(hex: 0x123456)",
                "let accent = Color(red: 0.1, green: 0.2, blue: 0.3)",
                "let accent = UIColor(red: 0.1, green: 0.2, blue: 0.3, alpha: 1)",
            ],
            passing: [
                "let accent = MonacoTheme.brand",
                "let accent = Color(white: 0.5)",
            ],
            applies: { path, _ in !path.hasPrefix("apps/mobile/Monaco/Design/") }
        ),
        DesignScaleRules.fixedFont,
        DesignScaleRules.spacing,
        DesignScaleRules.noGradient,
        roundedBorderField,
        seeAll,
        coinGlyph,
        gutter,
        DesignTokenRules.rowHeight,
        DesignTokenRules.compactTarget,
        DesignTokenRules.noWeightOnRole,
        DesignTokenRules.unmaskedMoneyFont,
        DesignTokenRules.directPostHogMask,
        RepoRule(
            name: "flow-switch",
            roots: productCode,
            pattern:
                #"(?s)\b(\w+)\s*:\s*Flow\d+[a-z]?(?:Outcome|Scenario)\b.*?\bswitch\s+\1\s*\{[^}]*?\bdefault\s*:"#
                + #"|\bswitch\s+[^{\n]*\bFlow\d+[a-z]?(?:Outcome|Scenario)\b[^{\n]*\{[^}]*?\bdefault\s*:"#
                + #"|\bextension\s+Flow\d+[a-z]?(?:Outcome|Scenario)\b.*?\bswitch\s+self\s*\{[^}]*?\bdefault\s*:"#,
            message: "A switch over a flow outcome or scenario lists every case; a default hides a new outcome.",
            failing: [
                "func show(_ outcome: Flow01Outcome) {\n    switch outcome {\n    case .ok: break\n    default: break\n    }\n}",
                "let outcome: Flow01Outcome = .ok\nswitch outcome {\ncase .ok: break\n@unknown default: break\n}",
                "switch Flow01aOutcome(code: code) {\ncase .ok: break\ndefault: break\n}",
                "extension Flow00Outcome {\n    var title: String {\n        switch self {\n        case .ok: \"Sent\"\n"
                    + "        default: \"Failed\"\n        }\n    }\n}",
                "let scenario: Flow00Scenario = .unauthorized\nswitch scenario {\ncase .unauthorized: break\ndefault: break\n}",
            ],
            passing: [
                "func show(_ outcome: Flow01Outcome) {\n    switch outcome {\n    case .ok: break\n"
                    + "    case .unauthorized, .interrupted: break\n    }\n}",
                "func show(_ mode: Mode) {\n    switch mode {\n    case .a: break\n    default: break\n    }\n}",
                "let outcome: Flow01Outcome = .ok\nswitch code {\ncase \"x\": break\ndefault: break\n}",
            ],
            requiredLiteral: "Flow"
        ),
        FeaturePatternRules.construct,
        FeaturePatternRules.viewHints,
        FeaturePatternRules.observable,
        FeaturePatternRules.decode,
        FeaturePatternRules.coreSwiftUI,
        TestIsolationRules.mainActorSyncThrows,
        TestIsolationRules.monacoTestsImportSwiftUI,
    ]
}

enum DesignScaleRules {
    static let fixedFont = RepoRule(
        name: "fixed-font",
        roots: ["apps/mobile/Monaco"],
        pattern: #"\.system\(\s*size:"#,
        message: "Text uses a text style or a MonacoTheme font so it scales with Dynamic Type.",
        failing: [
            ".font(.system(size: 14))",
            ".font(.system(size: 17, weight: .semibold))",
            ".font(.system(size: 8))",
            ".font(.system(size: max(11, size * 0.14), weight: .semibold))",
            ".font(.system(size: size * 0.425, weight: .medium))",
            ".font(Font.system(size: 12, weight: .semibold))",
            ".font(.system(\n    size: 12,\n    weight: .semibold\n))",
        ],
        passing: [
            ".font(.body)",
            ".font(MonacoTheme.Typo.body)",
            ".font(.system(.body, design: .monospaced))",
        ],
        applies: { path, _ in !path.hasPrefix("apps/mobile/Monaco/Design/") }
    )

    static let spacing = RepoRule(
        name: "spacing-scale",
        roots: ["apps/mobile/Monaco"],
        pattern: #"\.padding\((?:[^)\d\n]*,\s*)?(?!(?:0|4|8|12|16|20|24|32)(?![\d.]))\d"#
            + #"|spacing:\s*(?!(?:0|4|8|12|16|20|24|32)(?![\d.]))\d"#
            + #"|cornerRadius:\s*(?!(?:12|16|18|24)(?![\d.]))\d"#,
        message: "Padding and spacing are MonacoTheme.Space tokens (4 8 12 16 20 24 32), radii are Radius tokens "
            + "(12 16 18 24). Hairlines, chart geometry and mark scaling have an allow-list row.",
        failing: [
            ".padding(.vertical, 14)",
            ".padding(9)",
            "HStack(alignment: .top, spacing: 10) {",
            "RoundedRectangle(cornerRadius: 22, style: .continuous)",
            "RoundedRectangle(cornerRadius: 1.5)",
            ".padding(.top, 4.5)",
        ],
        passing: [
            ".padding(.vertical, MonacoTheme.Space.sm)",
            ".padding(.horizontal, 16)",
            ".padding(.vertical, 0)",
            "VStack(spacing: 0) {",
            "HStack(spacing: 24) {",
            "RoundedRectangle(cornerRadius: MonacoTheme.Radius.field)",
            "RoundedRectangle(cornerRadius: 18, style: .continuous)",
        ]
    )

    static let noGradient = RepoRule(
        name: "gradient",
        roots: ["apps/mobile/Monaco"],
        pattern: #"\b(Linear|Radial|Angular|Elliptical|Mesh)Gradient\b|\.gradient\b|Gradient\("#,
        message: "A gradient belongs in a material or part under Design/. A screen uses that part.",
        failing: [
            "LinearGradient(colors: [.red, .blue], startPoint: .top, endPoint: .bottom)",
            ".fill(RadialGradient(colors: [.red, .blue], center: .center, startRadius: 0, endRadius: 20))",
            "AngularGradient(gradient: Gradient(colors: [.red]), center: .center)",
            "MeshGradient(width: 2, height: 2, points: [], colors: [])",
            ".fill(Color.red.gradient)",
            "let stops = Gradient(colors: [.red, .blue])",
        ],
        passing: [
            ".fill(MonacoTheme.profit.opacity(MonacoLineStyle.fillOpacity))",
            "let gradientRule = \"flat\"",
            "context.fill(area, with: .color(tint))",
        ],
        applies: { path, _ in !path.hasPrefix("apps/mobile/Monaco/Design/") }
    )
}

enum FeaturePatternRules {
    static let construct = RepoRule(
        name: "feature-construct",
        roots: ["apps/mobile/Monaco/Features"],
        pattern: #"(?<![A-Za-z0-9_])(?:APIClient|HintStream)\("#,
        message: "A feature receives its APIClient and HintStream. It does not construct them. A #Preview may.",
        failing: [
            "APIClient(",
            "HintStream(",
            "let api = APIClient(serverURL: url)",
        ],
        passing: [
            "MonacoAPIClient()",
            "FakeHintStream()",
            "#Preview {\nAPIClient(\n}",
        ],
        skipsPreviewBlocks: true,
        applies: { path, _ in !path.contains("/Features/Shell/") }
    )

    static let viewHints = RepoRule(
        name: "view-hints",
        roots: ["apps/mobile/Monaco/Features"],
        pattern: #"\.hints\(matching:"#,
        message: "The model subscribes to hints. The view does not.",
        failing: [#".hints(matching: .user(what: "ping_echoed"))"#],
        passing: ["func hints(matching: HintFilter)"]
    )

    static let observable = RepoRule(
        name: "feature-observable",
        roots: ["apps/mobile/Monaco/Features"],
        pattern: #"(?<![A-Za-z0-9_])@Observable\b"#,
        message: "Screen state is a model in MonacoCore. A feature view does not declare @Observable.",
        failing: ["@Observable final class HomeModel"],
        passing: ["@ObservableObject", "let observable = true"],
        applies: { path, _ in
            !path.contains("/Features/Shell/") && !path.contains("/Features/Debug/")
        }
    )

    static let decode = RepoRule(
        name: "feature-decode",
        roots: ["apps/mobile/Monaco/Features"],
        pattern: #"\bJSONDecoder\b"#,
        message: "Decoding belongs to the generated client.",
        failing: ["let decoder = JSONDecoder()"],
        passing: ["JSONEncoder()"]
    )

    static let coreSwiftUI = RepoRule(
        name: "core-swiftui",
        roots: ["packages/mobile-core/Sources/MonacoCore"],
        pattern: #"import SwiftUI|canImport\(SwiftUI\)"#,
        message: "MonacoCore stays host-testable and does not import SwiftUI.",
        failing: ["import SwiftUI", "#if canImport(SwiftUI)"],
        passing: ["import MonacoCore"]
    )
}

enum TestIsolationRules {
    static let mainActorSyncThrows = RepoRule(
        name: "mainactor-sync-throws",
        roots: RepoRules.testCode,
        pattern: "",
        message: "A @MainActor XCTestCase whose tests are all sync, or a sync throws test on one, "
            + "aborts XCTest discovery on Linux. Make the tests async (async throws).",
        failing: [
            "@MainActor\nfinal class FooTests: XCTestCase {\n    func testFoo() throws {\n    }\n}",
            "@MainActor final class FooTests: XCTestCase {\n    func testFoo() throws {\n    }\n}",
            "final class FooTests: XCTestCase {}\n\n@MainActor\nextension FooTests {\n"
                + "    func testBar() throws {\n        let x = { 1 }\n    }\n}",
            "@MainActor\nfinal class FooTests: XCTestCase {\n    func testFoo() {\n    }\n}",
            "@MainActor\nfinal class FooTests: XCTestCase {\n    func testFoo() async {\n    }\n\n"
                + "    func testBar() throws {\n    }\n}",
        ],
        passing: [
            "@MainActor\nfinal class FooTests: XCTestCase {\n    func testFoo() async throws {\n    }\n}",
            "@MainActor\nfinal class FooTests: XCTestCase {\n    func testFoo() {\n    }\n\n"
                + "    func testBar() async {\n    }\n}",
            "final class FooTests: XCTestCase {\n    func testFoo() throws {\n    }\n}",
            "@MainActor\nfinal class FooTests: XCTestCase {\n    func helper() throws {\n    }\n}\n\n"
                + "final class BarTests: XCTestCase {\n    func testBar() throws {\n    }\n}",
            "@MainActor\nfinal class FooTests: XCTestCase {\n    // func testFoo() throws {\n}",
        ],
        requiredLiteral: "@MainActor",
        scan: syncThrowsLines
    )

    static let swiftUIViewType =
        #"\b(?:EmptyView|AnyView|Text|VStack|HStack|ZStack|ScrollView|GeometryReader|"#
        + #"UIHostingController|ImageRenderer|ViewBuilder)\b"#
    static let stringLiterals = #""{3}[\s\S]*?"{3}|"(?:[^"\\\n]|\\.)*""#

    static func swiftUIViewTypeLines(in text: NSString) throws -> [Int] {
        let literals = try NSRegularExpression(pattern: stringLiterals)
        let code = literals.stringByReplacingMatches(
            in: text as String, range: NSRange(location: 0, length: text.length), withTemplate: "\"\"")
        let types = try NSRegularExpression(pattern: swiftUIViewType)
        return types.matches(in: code, range: NSRange(location: 0, length: (code as NSString).length)).map {
            code.prefix($0.range.location).filter { $0 == "\n" }.count + 1
        }
    }

    static let swiftUIImportLine = #"(?m)^[ \t]*(?:@preconcurrency[ \t]+)?import[ \t]+SwiftUI[ \t]*$"#

    static let monacoTestsImportSwiftUI = RepoRule(
        name: "monacotests-import-swiftui",
        roots: ["apps/mobile/MonacoTests"],
        pattern: "",
        message: "Add import SwiftUI: this MonacoTests file uses a SwiftUI type, "
            + #"and without the import the Xcode build fails with "cannot find type ... in scope"."#,
        failing: [
            "CabalCover<EmptyView>.cornerRadius(for: .heroInset)",
            "let host = UIHostingController(rootView: view)",
            "let body = VStack { Text(\"hi\") }",
        ],
        passing: [
            "import SwiftUI",
            "XCTAssertEqual(row.title, \"Text size\")",
            "let textStyle = TextStyle.body",
            "let source = \"\"\"\n    VStack { Text(name) }\n    \"\"\"",
            "let source = \"Text(name)\"",
        ],
        scan: swiftUIViewTypeLines,
        applies: { path, contents in
            guard path.hasPrefix("apps/mobile/MonacoTests/"),
                let importLine = try? NSRegularExpression(pattern: swiftUIImportLine)
            else { return false }
            let whole = NSRange(location: 0, length: contents.length)
            return importLine.firstMatch(in: contents as String, range: whole) == nil
        }
    )

    private static let typeKeyword = #"\b(?:class|extension|struct|actor)\b"#
    private static let xcTestCaseTypeKeyword = #"\b(?:class|extension)\b"#
    private static let testSignature = #"\bfunc\s+test\w*\s*\(\s*\)([^{]*)"#
    private static let stringLiteral = #""(?:[^"\\]|\\.)*""#
    private static let lineComment = #"//.*$"#
    private static let typeKeywordRegex = RuleRegex()
    private static let testSignatureRegex = RuleRegex()
    private static let stringLiteralRegex = RuleRegex()
    private static let lineCommentRegex = RuleRegex()

    private struct Scope {
        var isolated: Bool
        var talliesTests = false
        var firstTestLine: Int?
        var hasAsyncTest = false
    }

    static func syncThrowsLines(in text: NSString) throws -> [Int] {
        var found: [Int] = []
        var scopes: [Scope] = []
        var pendingAttribute = false
        var pendingType: Bool?
        var pendingTalliesTests = false
        var source = text as String
        source.makeContiguousUTF8()
        for (offset, raw) in source.split(separator: "\n", omittingEmptySubsequences: false).enumerated() {
            let line = try code(String(raw))
            let trimmed = line.trimmingCharacters(in: .whitespaces)
            let isolated = pendingAttribute || trimmed.hasPrefix("@MainActor")
            if try declaresType(line), !trimmed.hasPrefix("func ") {
                pendingType = isolated || (scopes.last?.isolated ?? false)
                pendingTalliesTests = line.range(of: xcTestCaseTypeKeyword, options: .regularExpression) != nil
            }
            if trimmed.hasPrefix("@"), !trimmed.contains("{") {
                pendingAttribute = pendingAttribute || trimmed.hasPrefix("@MainActor")
            } else if !trimmed.isEmpty {
                pendingAttribute = false
            }
            if let effects = try testEffects(line), let index = scopes.indices.last, scopes[index].isolated {
                let isAsync = effects.range(of: #"\basync\b"#, options: .regularExpression) != nil
                let isThrows = effects.range(of: #"\bthrows\b"#, options: .regularExpression) != nil
                if isThrows, !isAsync { found.append(offset + 1) }
                if scopes[index].talliesTests {
                    scopes[index].hasAsyncTest = scopes[index].hasAsyncTest || isAsync
                    scopes[index].firstTestLine = scopes[index].firstTestLine ?? offset + 1
                }
            }
            for character in line {
                if character == "{" {
                    scopes.append(
                        Scope(
                            isolated: pendingType ?? (scopes.last?.isolated ?? false),
                            talliesTests: pendingType != nil && pendingTalliesTests))
                    pendingType = nil
                    pendingTalliesTests = false
                } else if character == "}", let closed = scopes.popLast() {
                    if closed.talliesTests, closed.isolated, !closed.hasAsyncTest, let first = closed.firstTestLine {
                        found.append(first)
                    }
                }
            }
        }
        return Array(Set(found)).sorted()
    }

    private static func declaresType(_ line: String) throws -> Bool {
        let regex = try typeKeywordRegex.for(pattern: typeKeyword)
        return regex.firstMatch(in: line, range: NSRange(line.startIndex..., in: line)) != nil
    }

    private static func testEffects(_ line: String) throws -> Substring? {
        let regex = try testSignatureRegex.for(pattern: testSignature)
        guard let match = regex.firstMatch(in: line, range: NSRange(line.startIndex..., in: line)),
            let tail = Range(match.range(at: 1), in: line)
        else { return nil }
        return line[tail]
    }

    private static func code(_ line: String) throws -> String {
        var result = line
        if result.contains("\"") {
            let regex = try stringLiteralRegex.for(pattern: stringLiteral)
            result = regex.stringByReplacingMatches(
                in: result, range: NSRange(result.startIndex..., in: result), withTemplate: "\"\"")
        }
        if result.contains("//") {
            let regex = try lineCommentRegex.for(pattern: lineComment)
            result = regex.stringByReplacingMatches(
                in: result, range: NSRange(result.startIndex..., in: result), withTemplate: "")
        }
        return result
    }
}

enum RepoTree {
    static let root = URL(fileURLWithPath: #filePath)
        .deletingLastPathComponent()
        .deletingLastPathComponent()
        .deletingLastPathComponent()
        .deletingLastPathComponent()
        .deletingLastPathComponent()
    static let allowlist = "packages/mobile-core/Tests/MonacoCoreTests/RepoRulesAllowlist.txt"
    static let ownFile = "packages/mobile-core/Tests/MonacoCoreTests/RepoRulesTests.swift"
    private static let cache = Cache()

    private final class Cache: @unchecked Sendable {
        let lock = NSLock()
        var filesByDirectory: [String: [String]] = [:]
        var contentsByPath: [String: NSString] = [:]
    }

    static func swiftFiles(under directory: String) -> [String] {
        cache.lock.lock()
        defer { cache.lock.unlock() }
        if let files = cache.filesByDirectory[directory] { return files }
        let base = root.appendingPathComponent(directory).path
        guard let walk = FileManager.default.enumerator(atPath: base) else { return [] }
        var files: [String] = []
        while let relative = walk.nextObject() as? String {
            if (relative as NSString).lastPathComponent == ".build" {
                walk.skipDescendants()
            } else if relative.hasSuffix(".swift") {
                files.append(directory + "/" + relative)
            }
        }
        let result = files.filter { $0 != ownFile }
        cache.filesByDirectory[directory] = result
        return result
    }

    static func read(_ path: String) throws -> NSString {
        cache.lock.lock()
        defer { cache.lock.unlock() }
        if let contents = cache.contentsByPath[path] { return contents }
        let contents = try NSString(
            contentsOf: root.appendingPathComponent(path), encoding: String.Encoding.utf8.rawValue)
        cache.contentsByPath[path] = contents
        return contents
    }

    static func counts(for rule: RepoRule) throws -> [String: Int] {
        var counts: [String: Int] = [:]
        for path in rule.roots.flatMap(swiftFiles(under:)) {
            let contents = try read(path)
            guard rule.applies(path, contents) else { continue }
            let found = try rule.matches(in: contents)
            if found > 0 {
                counts[path] = found
            }
        }
        return counts
    }

    static func allowed() throws -> [String: [String: Int]] {
        var rows: [String: [String: Int]] = [:]
        for line in (try read(allowlist) as String).split(separator: "\n") {
            let fields = line.split(separator: "\t").map(String.init)
            guard fields.count == 3, let count = Int(fields[2]) else {
                throw RepoRulesError.malformedRow(String(line))
            }
            rows[fields[0], default: [:]][fields[1]] = count
        }
        return rows
    }
}

enum RepoRulesError: Error {
    case malformedRow(String)
}

private struct RequiredReasonAPI {
    let token: String
    let category: String
    let regex: NSRegularExpression
}

private enum RequiredReason {
    static let manifestPath = "apps/mobile/Monaco/PrivacyInfo.xcprivacy"
    static let roots = ["apps/mobile/Monaco", "packages/mobile-core/Sources"]

    private static let tokens: [(token: String, category: String, pattern: String)] = [
        ("UserDefaults", "NSPrivacyAccessedAPICategoryUserDefaults", #"\bUserDefaults\b"#),
        ("@AppStorage", "NSPrivacyAccessedAPICategoryUserDefaults", #"@AppStorage\b"#),
        ("systemUptime", "NSPrivacyAccessedAPICategorySystemBootTime", #"\bsystemUptime\b"#),
        ("mach_absolute_time", "NSPrivacyAccessedAPICategorySystemBootTime", #"\bmach_absolute_time\b"#),
        (
            "creationDate",
            "NSPrivacyAccessedAPICategoryFileTimestamp",
            #"\b"# + "creation" + "Date" + #"(?:Key)?\b"#
        ),
        (
            "modificationDate",
            "NSPrivacyAccessedAPICategoryFileTimestamp",
            #"\b"# + "modification" + "Date" + #"(?:Key)?\b"#
        ),
        (
            "contentModificationDate",
            "NSPrivacyAccessedAPICategoryFileTimestamp",
            #"\b"# + "content" + "Modification" + "Date" + #"(?:Key)?\b"#
        ),
        ("attributesOfItem", "NSPrivacyAccessedAPICategoryFileTimestamp", #"\battributesOfItem\b"#),
        ("getattrlist", "NSPrivacyAccessedAPICategoryFileTimestamp", #"\bgetattrlist\b"#),
        (
            "volumeAvailableCapacity",
            "NSPrivacyAccessedAPICategoryDiskSpace",
            #"\b"# + "volume" + "AvailableCapacity"
                + #"(?:ForImportantUsage|ForOpportunisticUsage)?(?:Key)?\b"#
        ),
        ("systemFreeSize", "NSPrivacyAccessedAPICategoryDiskSpace", #"\bsystemFreeSize\b"#),
        ("statfs", "NSPrivacyAccessedAPICategoryDiskSpace", #"\bstatfs\b"#),
        ("activeInputModes", "NSPrivacyAccessedAPICategoryActiveKeyboards", #"\bactiveInputModes\b"#),
    ]

    static func categories(in plist: Data) throws -> Set<String> {
        let root = try PropertyListSerialization.propertyList(from: plist, options: [], format: nil)
        guard let dict = root as? [String: Any] else { return [] }
        let types = dict["NSPrivacyAccessedAPITypes"] as? [[String: Any]] ?? []
        return Set(types.compactMap { $0["NSPrivacyAccessedAPIType"] as? String })
    }

    static func violations(files: [(path: String, text: String)], declared: Set<String>) throws -> [String] {
        let apis = try tokens.map { token, category, pattern in
            RequiredReasonAPI(token: token, category: category, regex: try NSRegularExpression(pattern: pattern))
        }
        var used = Set<String>()
        var missing: [String] = []
        for file in files.sorted(by: { $0.path < $1.path }) {
            record(file, apis: apis, declared: declared, used: &used, missing: &missing)
        }
        return missing + declared.subtracting(used).sorted().map { "unused category \($0)" }
    }

    private static func record(
        _ file: (path: String, text: String),
        apis: [RequiredReasonAPI],
        declared: Set<String>,
        used: inout Set<String>,
        missing: inout [String]
    ) {
        guard apis.contains(where: { file.text.contains($0.token) }) else { return }
        let rows = file.text.split(separator: "\n", omittingEmptySubsequences: false)
        for (offset, row) in rows.enumerated() {
            let line = String(row)
            let range = NSRange(line.startIndex..., in: line)
            for api in apis
            where line.contains(api.token)
                && api.regex.firstMatch(in: line, range: range) != nil
            {
                used.insert(api.category)
                guard declared.contains(api.category) else {
                    missing.append(need(file.path, line: offset + 1, api: api))
                    continue
                }
            }
        }
    }

    private static func need(_ path: String, line: Int, api: RequiredReasonAPI) -> String {
        "\(path):\(line): \(api.token) needs \(api.category) in PrivacyInfo.xcprivacy"
    }
}

final class RepoRulesTests: XCTestCase {
    func testEveryRuleFlagsItsFailingFixturesAndPassesItsPassingOnes() throws {
        for rule in RepoRules.all {
            for fixture in rule.failing {
                XCTAssertGreaterThan(
                    try rule.matches(in: fixture as NSString), 0, "\(rule.name) should flag: \(fixture)")
            }
            for fixture in rule.passing {
                XCTAssertEqual(try rule.matches(in: fixture as NSString), 0, "\(rule.name) should pass: \(fixture)")
            }
        }
    }

    func testAMonacoTestsFileUsingEmptyViewNeedsImportSwiftUI() throws {
        let rule = try XCTUnwrap(RepoRules.all.first { $0.name == "monacotests-import-swiftui" })
        let path = "apps/mobile/MonacoTests/CabalHeaderTapsTests.swift"
        let body = """
            import MonacoAPI
            import Testing

            @testable import Monaco

            @MainActor
            struct CabalHeaderTapsTests {
                @Test func onlyTheCreatorCanChangeThePicture() {
                    #expect(CabalHeaderSlot.canChangePicture(.sample(role: "creator")))
                    #expect(!CabalHeaderSlot.canChangePicture(.sample(role: "member")))
                    #expect(!CabalHeaderSlot.canChangePicture(.sample(role: nil)))
                }

                @Test func coverHeightIs136() {
                    #expect(CabalPageMetrics.coverHeight == 136)
                }

                @Test func insetCoverUsesCardRadiusAndNoScrim() {
                    #expect(CabalCover<EmptyView>.cornerRadius(for: .heroInset) == MonacoTheme.Radius.card)
                    #expect(CabalCover<EmptyView>.overlay(for: .heroInset, reduceTransparency: false) == nil)
                    #expect(CabalCover<EmptyView>.overlay(for: .heroInset, reduceTransparency: true) == nil)
                }
            }
            """
        let withoutImport = body as NSString
        let withImport = ("import SwiftUI\n" + body) as NSString
        XCTAssertTrue(rule.applies(path, withoutImport))
        XCTAssertGreaterThan(try rule.matches(in: withoutImport), 0)
        XCTAssertFalse(rule.applies(path, withImport))
    }

    func testAllSyncMainActorTestsThatCrashedLinuxDiscoveryAreFlaggedUntilTheyAreAsync() throws {
        let allSync = """
            import MonacoCore
            import XCTest

            @MainActor
            final class GifPlaybackBudgetTests: XCTestCase {
                func testReleasingASlotLetsAWaitingTileClaimIt() {
                    let budget = GifPlaybackBudget(limit: 1)
                    XCTAssertTrue(budget.claim("a"))
                    XCTAssertFalse(budget.claim("b"))
                    let before = budget.revision

                    budget.release("a")

                    XCTAssertGreaterThan(budget.revision, before)
                    XCTAssertTrue(budget.claim("b"))
                }

                func testClaimingAHeldIdTakesNoSecondSlot() {
                    let budget = GifPlaybackBudget(limit: 1)
                    XCTAssertTrue(budget.claim("a"))
                    XCTAssertTrue(budget.claim("a"))
                    XCTAssertFalse(budget.claim("b"))
                }

                func testReleasingAnIdWithoutASlotLeavesRevisionUnchanged() {
                    let budget = GifPlaybackBudget(limit: 1)
                    let before = budget.revision

                    budget.release("a")

                    XCTAssertEqual(budget.revision, before)
                }
            }

            """
        let asyncTests = allSync.replacingOccurrences(of: "() {", with: "() async {")
        XCTAssertEqual(try TestIsolationRules.syncThrowsLines(in: allSync as NSString), [6])
        XCTAssertEqual(try TestIsolationRules.syncThrowsLines(in: asyncTests as NSString), [])
    }

    func testTheCopyRuleBansOffVoiceWords() throws {
        let copy = try XCTUnwrap(RepoRules.all.first { $0.name == "copy" })
        for line in [
            #"Text("Also send to channel")"#,
            #"MonacoToast(message: "Could not read that picture.")"#,
            #"Text("\(count) Followers")"#,
            #"Text("12 Following")"#,
        ] {
            XCTAssertGreaterThan(try copy.matches(in: line as NSString), 0, "copy should flag: \(line)")
        }
        for line in [#"Text("1 follower")"#, #"Button("Following") {"#, #"MonacoToast(message: "Couldn't read it.")"#] {
            XCTAssertEqual(try copy.matches(in: line as NSString), 0, "copy should pass: \(line)")
        }
    }

    func testTheTreeStaysWithinTheAllowlist() throws {
        let allowed = try RepoTree.allowed()
        let names = Set(RepoRules.all.map(\.name))
        for rule in allowed.keys where !names.contains(rule) {
            XCTFail("\(RepoTree.allowlist) has rows for unknown rule \(rule)")
        }
        for rule in RepoRules.all {
            let found = try RepoTree.counts(for: rule)
            let rows = allowed[rule.name, default: [:]]
            for (path, count) in found.sorted(by: { $0.key < $1.key }) where count > rows[path, default: 0] {
                var lines = ""
                if let scan = rule.scan {
                    lines = " at lines " + (try scan(RepoTree.read(path))).map(String.init).joined(separator: ", ")
                }
                XCTFail("\(rule.name) \(path)\(lines) \(rows[path, default: 0]) -> \(count): \(rule.message)")
            }
        }
    }

    func testTheRepoRootHoldsBothSwiftTrees() {
        XCTAssertFalse(RepoTree.swiftFiles(under: "apps/mobile/Monaco").isEmpty)
        XCTAssertFalse(RepoTree.swiftFiles(under: "packages/mobile-core/Sources").isEmpty)
    }

    func testThePrivacyManifestCoversEveryRequiredReasonTheAppUses() throws {
        let plist = try Data(contentsOf: RepoTree.root.appendingPathComponent(RequiredReason.manifestPath))
        let declared = try RequiredReason.categories(in: plist)
        var files: [(path: String, text: String)] = []
        for root in RequiredReason.roots {
            for path in RepoTree.swiftFiles(under: root) {
                files.append((path, try RepoTree.read(path) as String))
            }
        }
        XCTAssertEqual(try RequiredReason.violations(files: files, declared: declared), [])
    }

    func testRequiredReasonNamesTheCategoryACallNeeds() throws {
        let boot = "NSPrivacyAccessedAPICategorySystemBootTime"
        let disk = "NSPrivacyAccessedAPICategoryDiskSpace"
        let plant = "apps/mobile/Monaco/Plant.swift"
        let uptime = [
            (
                path: plant,
                text: "let defaults = UserDefaults.standard\nlet t = ProcessInfo.processInfo.systemUptime\n"
            )
        ]
        XCTAssertEqual(
            try RequiredReason.violations(files: uptime, declared: ["NSPrivacyAccessedAPICategoryUserDefaults"]),
            ["\(plant):2: systemUptime needs \(boot) in PrivacyInfo.xcprivacy"]
        )
        let capacity = [(path: plant, text: "let free = url.volumeAvailableCapacity\n")]
        XCTAssertEqual(
            try RequiredReason.violations(files: capacity, declared: []),
            ["\(plant):1: volumeAvailableCapacity needs \(disk) in PrivacyInfo.xcprivacy"]
        )
        XCTAssertEqual(
            try RequiredReason.violations(
                files: [(path: plant, text: "let quiet = 1\n")],
                declared: ["NSPrivacyAccessedAPICategoryActiveKeyboards"]
            ),
            ["unused category NSPrivacyAccessedAPICategoryActiveKeyboards"]
        )
        XCTAssertEqual(
            try RequiredReason.violations(
                files: uptime,
                declared: ["NSPrivacyAccessedAPICategoryUserDefaults", boot]
            ),
            []
        )
    }

    func testRequiredReasonMapsEveryApiTokenToItsCategory() throws {
        let samples = [
            ("UserDefaults.standard", "UserDefaults", "NSPrivacyAccessedAPICategoryUserDefaults"),
            ("@AppStorage(\"k\") var mode = 1", "@AppStorage", "NSPrivacyAccessedAPICategoryUserDefaults"),
            ("ProcessInfo.processInfo.systemUptime", "systemUptime", "NSPrivacyAccessedAPICategorySystemBootTime"),
            ("mach_absolute_time()", "mach_absolute_time", "NSPrivacyAccessedAPICategorySystemBootTime"),
            ("attrs.creationDate", "creationDate", "NSPrivacyAccessedAPICategoryFileTimestamp"),
            (
                "try url.resourceValues(forKeys: [.creationDateKey])",
                "creationDate",
                "NSPrivacyAccessedAPICategoryFileTimestamp"
            ),
            ("attrs.modificationDate", "modificationDate", "NSPrivacyAccessedAPICategoryFileTimestamp"),
            (
                "attrs.contentModificationDate",
                "contentModificationDate",
                "NSPrivacyAccessedAPICategoryFileTimestamp"
            ),
            (
                "try manager.attributesOfItem(atPath: path)",
                "attributesOfItem",
                "NSPrivacyAccessedAPICategoryFileTimestamp"
            ),
            ("getattrlist(path, &attr, &buf, size, 0)", "getattrlist", "NSPrivacyAccessedAPICategoryFileTimestamp"),
            ("url.volumeAvailableCapacity", "volumeAvailableCapacity", "NSPrivacyAccessedAPICategoryDiskSpace"),
            (
                "try url.resourceValues(forKeys: [.volumeAvailableCapacityForImportantUsageKey])",
                "volumeAvailableCapacity",
                "NSPrivacyAccessedAPICategoryDiskSpace"
            ),
            ("attrs.systemFreeSize", "systemFreeSize", "NSPrivacyAccessedAPICategoryDiskSpace"),
            ("statfs(path, &stats)", "statfs", "NSPrivacyAccessedAPICategoryDiskSpace"),
            ("UITextInputMode.activeInputModes", "activeInputModes", "NSPrivacyAccessedAPICategoryActiveKeyboards"),
        ]
        for (text, token, category) in samples {
            let found = try RequiredReason.violations(
                files: [("apps/mobile/Monaco/Sample.swift", text)],
                declared: []
            )
            let message = "apps/mobile/Monaco/Sample.swift:1: \(token) needs \(category) in PrivacyInfo.xcprivacy"
            XCTAssertEqual(found, [message], text)
        }
    }
}

extension RepoRules {
    static let roundedBorderField = RepoRule(
        name: "rounded-border-field",
        roots: ["apps/mobile/Monaco"],
        pattern: #"\.roundedBorder\b"#,
        message: "A text field draws with monacoFieldChrome, not the system rounded box.",
        failing: [".textFieldStyle(.roundedBorder)"],
        passing: [".monacoFieldChrome(isFocused: focused)", ".textFieldStyle(.plain)"]
    )

    static let coinGlyph = RepoRule(
        name: "coin-glyph",
        roots: ["apps/mobile/Monaco/Features"],
        pattern: #"StockMark\(systemImage:"#,
        message: "The gold coin is for stocks. A row that leads with a glyph uses SunkenGlyphMark(systemImage:).",
        failing: [#"leading: { StockMark(systemImage: "gearshape") }"#],
        passing: [
            #"leading: { SunkenGlyphMark(systemImage: "gearshape") }"#,
            "StockMark(symbol: row.symbol, size: 40)",
        ]
    )

    static let gutter = RepoRule(
        name: "gutter",
        roots: ["apps/mobile/Monaco"],
        pattern: #"\.padding\(\.horizontal, MonacoTheme\.Space\.m\)"#,
        message:
            "Every screen edge inset is MonacoTheme.Space.gutter; Space.m is never a side inset. Inner spacing in a card, bubble or pill goes in the allow list.",
        failing: [
            ".padding(.horizontal, MonacoTheme.Space.m)",
            "MonacoSectionHeader(\"Cabals\").padding(.horizontal, MonacoTheme.Space.m)",
        ],
        passing: [
            ".padding(.horizontal, MonacoTheme.Space.gutter)",
            ".padding(.vertical, MonacoTheme.Space.m)",
            ".padding(.horizontal, MonacoTheme.Space.sm)",
        ],
        applies: { path, _ in path.hasPrefix("apps/mobile/Monaco/Features/") }
    )

    static let seeAll = RepoRule(
        name: "see-all",
        roots: ["apps/mobile/Monaco/Features"],
        pattern: #"(NavigationLink|Text)\("See all""#,
        message: "A See all is MonacoSectionHeader's trailing action, not a bare link or text.",
        failing: [#"NavigationLink("See all", value: route)"#, #"Text("See all")"#],
        passing: [#"MonacoSectionHeader("Activity", trailing: "See all") { open() }"#],
        applies: { path, _ in !path.hasSuffix("Proposals/ProposalDetailSlot.swift") }
    )
}

enum DesignTokenRules {
    static let rowHeight = RepoRule(
        name: "row-height",
        roots: ["apps/mobile/Monaco/Features"],
        pattern: #"minHeight:\s*(?:60|64)\b"#,
        message: "A row is MonacoRowLayout.minHeight tall. Use the token, not a literal.",
        failing: [".frame(minHeight: 60)", ".frame(maxWidth: .infinity, minHeight: 64)"],
        passing: [".frame(minHeight: MonacoRowLayout.minHeight)", ".frame(minHeight: 44)", ".frame(minHeight: 640)"]
    )

    static let compactTarget = RepoRule(
        name: "compact-target",
        roots: ["apps/mobile/Monaco/Features"],
        pattern: #"minHeight:\s*36\b"#,
        message: "A compact button is .monacoCompact, 36pt visible on a 44pt target. Do not draw the capsule by hand.",
        failing: [".frame(minHeight: 36)", ".frame(maxWidth: .infinity, minHeight: 36)"],
        passing: [".buttonStyle(.monacoCompact)", ".frame(minHeight: 44)", "SkeletonBlock(width: 140, height: 36)"]
    )

    static let noWeightOnRole = RepoRule(
        name: "no-weight-on-role",
        roots: ["apps/mobile/Monaco"],
        pattern: #"Typo\.\w+\.weight\("#,
        message: "A Typo role carries its weight. Use the strong role (headline, subheadStrong, captionStrong).",
        failing: [
            ".font(MonacoTheme.Typo.caption.weight(.semibold))",
            ".font(MonacoTheme.Typo.subhead.weight(.bold).monospacedDigit())",
        ],
        passing: [".font(MonacoTheme.Typo.captionStrong)", ".font(.subheadline.weight(.semibold))"]
    )

    static let unmaskedMoneyFont = RepoRule(
        name: "unmasked-money-font",
        roots: ["apps/mobile/Monaco"],
        pattern: #"\.moneyFont\("#,
        message:
            "A money figure uses moneyFigure(_:) so session replay masks it. moneyFont(_:) is for public market data, skeletons and dashes, and the row only shrinks.",
        failing: [".moneyFont(.row)", "Text(value).moneyFont(.hero, weight: .bold)"],
        passing: [".moneyFigure(.row)", "func moneyFont(_ style: MoneyStyle) -> some View {"],
        applies: { path, _ in !path.hasPrefix("apps/mobile/Monaco/Design/") }
    )

    static let directPostHogMask = RepoRule(
        name: "direct-posthog-mask",
        roots: ["apps/mobile/Monaco"],
        pattern: #"\.postHogMask\("#,
        message: "Mask through .monacoPrivate() so one modifier owns what session replay hides.",
        failing: [".postHogMask()", "SecretView().postHogMask(true)"],
        passing: [".monacoPrivate()", "postHogMaskReporter"],
        applies: { path, _ in !path.hasSuffix("/Design/MonacoPrivateData.swift") }
    )
}
