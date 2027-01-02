import Foundation
import Testing

/// App rules that read source text only, kept here so every PR runs them on Linux without building the app.
struct AppRepoRulesTests {
    static let taskOnEmptyViewOwners: [String: Int] = [:]

    @Test
    func noLoadingModifierSitsOnAViewThatCanRenderNothing() throws {
        let sources = try Self.appSources()
        let emptyTypes = sources.reduce(into: Set<String>()) { $0.formUnion(TaskOnEmptyViewRule.emptyTypes(in: $1.1)) }
        let flagged = sources.flatMap { path, source in
            TaskOnEmptyViewRule.violations(in: source, emptyTypes: emptyTypes).map { (path: path, line: $0) }
        }
        let unowned = flagged.filter { Self.taskOnEmptyViewOwners[$0.path] == nil }.map { "\($0.path):\($0.line)" }
        #expect(unowned.isEmpty, "a .task or .onAppear never runs on a view with no content: \(unowned)")

        let stale = Set(Self.taskOnEmptyViewOwners.keys).subtracting(flagged.map(\.path))
        #expect(stale.isEmpty, "owned files no longer flagged, drop them from the allow list: \(stale.sorted())")
    }

    @Test
    func noMaskedTextHidesItselfFromAccessibility() throws {
        let flagged = try Self.appSources().flatMap { path, source in
            PrivateMaskAccessibilityRule.violations(in: source).map { "\(path):\($0)" }
        }
        #expect(flagged.isEmpty, "use monacoPrivateFigure() so masked text stays accessible: \(flagged)")
    }

    @Test
    func noUITestTapsASwitchWithoutTapSwitch() throws {
        let flagged = try Self.appSources(under: "apps/mobile/MonacoUITests").flatMap { path, source in
            SwitchTapRule.violations(in: source).map { "\(path):\($0)" }
        }
        #expect(flagged.isEmpty, "a switch ignores a centre tap, use tapSwitch() instead: \(flagged)")
    }

    @Test
    func everyButtonPlaysThePressHaptic() throws {
        let flagged = try Self.appSources().flatMap { path, source in
            PressHapticRule.violations(in: source).map { "\(path):\($0)" }
        }
        #expect(flagged.isEmpty, "use .monacoPlain, .monacoSelect or a style with monacoPressFeedback: \(flagged)")
    }

    static func appSources(under directory: String = "apps/mobile/Monaco") throws -> [(String, String)] {
        let paths = RepoTree.swiftFiles(under: directory)
        try #require(!paths.isEmpty, "no Swift files under \(directory), so the rule would pass unread")
        return try paths.map { ($0, try RepoTree.read($0) as String) }
    }
}

enum PressHapticRule {
    static let silentStyle = #"\.buttonStyle\((\.plain|\.borderless|PlainButtonStyle\(\)|BorderlessButtonStyle\(\))\)"#
    static let styleDeclaration = #"^\s*(private |fileprivate )?struct \w+: ButtonStyle \{"#
    static let hapticMarks = ["monacoPressFeedback(", "MonacoButtonChrome(", "ButtonStyle().makeBody(configuration:"]

    static func violations(in source: String) -> [Int] {
        let lines = source.split(separator: "\n", omittingEmptySubsequences: false).map(String.init)
        let playsSelection = source.contains("Haptics.selection()")
        return lines.indices.filter { index in
            let line = lines[index]
            if line.range(of: silentStyle, options: .regularExpression) != nil { return true }
            if line.contains(".buttonStyle(.monacoSelect)") { return !playsSelection }
            guard line.range(of: styleDeclaration, options: .regularExpression) != nil else { return false }
            let body = lines[index...].prefix { $0 != "}" }.joined(separator: "\n")
            return !hapticMarks.contains { body.contains($0) }
        }.map { $0 + 1 }
    }
}

enum SwitchTapRule {
    static func violations(in source: String) -> [Int] {
        source.split(separator: "\n", omittingEmptySubsequences: false).enumerated().compactMap { index, line in
            line.range(of: #"switches\[[^\]]*\]\.(tap|coordinate)\("#, options: .regularExpression) == nil
                ? nil : index + 1
        }
    }
}

enum PrivateMaskAccessibilityRule {
    static let allowedIdentifiers: Set<String> = ["referral-code-field"]

    static func violations(in source: String) -> [Int] {
        let lines = source.split(separator: "\n", omittingEmptySubsequences: false).map {
            $0.trimmingCharacters(in: .whitespaces)
        }
        return lines.indices.filter { index in
            guard lines[index].hasPrefix(".monacoPrivate("),
                let next = lines[(index + 1)...].first(where: { !$0.isEmpty }),
                next.hasPrefix(".accessibilityIdentifier(")
            else { return false }
            return !allowedIdentifiers.contains { next.contains("\"\($0)\"") }
        }.map { $0 + 1 }
    }
}

enum TaskOnEmptyViewRule {
    static let loadingModifiers: Set<String> = ["task", "onAppear"]

    private static let openBrace = UInt16(UInt8(ascii: "{"))
    private static let closeBrace = UInt16(UInt8(ascii: "}"))
    private static let openParen = UInt16(UInt8(ascii: "("))
    private static let closeParen = UInt16(UInt8(ascii: ")"))
    private static let quote = UInt16(UInt8(ascii: "\""))
    private static let backslash = UInt16(UInt8(ascii: "\\"))
    private static let dot = UInt16(UInt8(ascii: "."))
    private static let space = UInt16(UInt8(ascii: " "))
    private static let newline = UInt16(UInt8(ascii: "\n"))
    private static let whitespace = Array(" \t\r\n".utf16)

    static func violations(in source: String, emptyTypes: Set<String> = []) -> [Int] {
        guard loadingModifiers.contains(where: { source.contains(".\($0)") }) else { return [] }
        let text = Array(source.utf16)
        let receivers =
            groups(in: text, source: source) + emptyViews(in: source) + computedViews(in: text, source: source)
            + childViews(of: emptyTypes, in: text, source: source)
        return Set(receivers.filter { loads(after: $0.end, in: text) }.map { line(of: $0.start, in: text) }).sorted()
    }

    private struct Receiver {
        let start: Int
        let end: Int
    }

    private static func groups(in text: [UInt16], source: String) -> [Receiver] {
        matches(of: #"\bGroup\s*\{"#, in: source).compactMap { range in
            let open = range.upperBound - 1
            guard let close = closing(open, in: text),
                canRenderNothing(string(text[(open + 1)..<close]))
            else { return nil }
            return Receiver(start: range.lowerBound, end: close + 1)
        }
    }

    private static func emptyViews(in source: String) -> [Receiver] {
        matches(of: #"\bEmptyView\(\)"#, in: source).map { Receiver(start: $0.lowerBound, end: $0.upperBound) }
    }

    private static func computedViews(in text: [UInt16], source: String) -> [Receiver] {
        emptyComputedViews(in: text, source: source).flatMap { name in
            matches(of: #"(?m)^[ \t]*\#(name)(?=\s*\.)"#, in: source).map { use in
                Receiver(start: use.upperBound - name.count, end: use.upperBound)
            }
        }
    }

    private static func emptyComputedViews(in text: [UInt16], source: String) -> [String] {
        matches(of: #"\bvar (\w+): some View \{"#, in: source).compactMap { range in
            let name = String(string(text[range]).dropFirst(4).prefix { $0 != ":" })
            let open = range.upperBound - 1
            guard name != "body", let close = closing(open, in: text),
                canRenderNothing(string(text[(open + 1)..<close]))
            else { return nil }
            return name
        }
    }

    static func emptyTypes(in source: String) -> Set<String> {
        let text = Array(source.utf16)
        return Set(
            matches(of: #"\bstruct (\w+)\b[^{]*\bView\b[^{]*\{"#, in: source).compactMap { range in
                let name = String(string(text[range]).dropFirst(7).prefix { $0.isLetter || $0.isNumber || $0 == "_" })
                guard let close = closing(range.upperBound - 1, in: text) else { return nil }
                let declaration = string(text[range.upperBound..<close])
                let members = Array(declaration.utf16)
                guard let body = matches(of: #"\bvar body: some View \{"#, in: declaration).first,
                    let bodyClose = closing(body.upperBound - 1, in: members)
                else { return nil }
                let bodyText = string(members[body.upperBound..<bodyClose])
                let root = bodyText.trimmingCharacters(in: .whitespacesAndNewlines)
                    .prefix { $0.isLetter || $0.isNumber || $0 == "_" }
                let emptyRoot = emptyComputedViews(in: members, source: declaration).contains(String(root))
                return canRenderNothing(bodyText) || emptyRoot ? name : nil
            }
        )
    }

    private static func childViews(of types: Set<String>, in text: [UInt16], source: String) -> [Receiver] {
        guard !types.isEmpty else { return [] }
        let names = types.sorted().joined(separator: "|")
        return matches(of: #"(?m)^[ \t]*(?:\#(names))\("#, in: source).compactMap { use in
            guard var end = closing(use.upperBound - 1, in: text, open: openParen, close: closeParen) else {
                return nil
            }
            let trailing = skipWhitespace(from: end + 1, in: text)
            if trailing < text.count, text[trailing] == openBrace {
                guard let close = closing(trailing, in: text) else { return nil }
                end = close
            }
            return Receiver(start: skipWhitespace(from: use.lowerBound, in: text), end: end + 1)
        }
    }

    private static func canRenderNothing(_ body: String) -> Bool {
        let text = Array(body.trimmingCharacters(in: .whitespacesAndNewlines).utf16)
        if text.starts(with: "if ".utf16) {
            return ifWithoutElse(text)
        }
        if text.starts(with: "switch ".utf16),
            let open = text.firstIndex(of: openBrace),
            let close = closing(open, in: text),
            text[(close + 1)...].allSatisfy(whitespace.contains)
        {
            let cases = string(text[(open + 1)..<close])
            return !matches(of: #":\s*EmptyView\(\)\s*(?=case\s|default\s*:|$)"#, in: cases).isEmpty
        }
        return false
    }

    private static func ifWithoutElse(_ text: [UInt16]) -> Bool {
        var index = 0
        while let open = text[index...].firstIndex(of: openBrace), let close = closing(open, in: text) {
            index = skipWhitespace(from: close + 1, in: text)
            guard text[index...].starts(with: "else".utf16) else {
                return index == text.count
            }
            index = skipWhitespace(from: index + 4, in: text)
            if index < text.count, text[index] == openBrace {
                return false
            }
        }
        return false
    }

    private static func loads(after end: Int, in text: [UInt16]) -> Bool {
        var index = skipWhitespace(from: end, in: text)
        while index < text.count, text[index] == dot {
            let name = string(text[(index + 1)...].prefix(while: isWord))
            if loadingModifiers.contains(name) {
                return true
            }
            index += 1 + name.count
            for bracket in [(openParen, closeParen), (openBrace, closeBrace)] {
                while index < text.count, text[index] == space { index += 1 }
                if index < text.count, text[index] == bracket.0 {
                    guard let close = closing(index, in: text, open: bracket.0, close: bracket.1) else { return false }
                    index = close + 1
                }
            }
            index = skipWhitespace(from: index, in: text)
        }
        return false
    }

    private static func closing(
        _ open: Int, in text: [UInt16], open opener: UInt16 = openBrace, close closer: UInt16 = closeBrace
    ) -> Int? {
        var depth = 0
        var inString = false
        var index = open
        while index < text.count {
            let character = text[index]
            if character == backslash && inString {
                index += 2
                continue
            }
            if character == quote {
                inString.toggle()
            } else if !inString && character == opener {
                depth += 1
            } else if !inString && character == closer {
                depth -= 1
                if depth == 0 { return index }
            }
            index += 1
        }
        return nil
    }

    private static func skipWhitespace(from start: Int, in text: [UInt16]) -> Int {
        var index = start
        while index < text.count, whitespace.contains(text[index]) { index += 1 }
        return index
    }

    private static func matches(of pattern: String, in source: String) -> [Range<Int>] {
        guard let regex = try? NSRegularExpression(pattern: pattern) else { return [] }
        return regex.matches(in: source, range: NSRange(location: 0, length: source.utf16.count)).map {
            $0.range.location..<($0.range.location + $0.range.length)
        }
    }

    private static func string(_ units: ArraySlice<UInt16>) -> String {
        String(decoding: units, as: UTF16.self)
    }

    private static func isWord(_ unit: UInt16) -> Bool {
        unit == 0x5F || (0x30...0x39).contains(unit) || (0x41...0x5A).contains(unit) || (0x61...0x7A).contains(unit)
    }

    private static func line(of index: Int, in text: [UInt16]) -> Int {
        text[..<index].filter { $0 == newline }.count + 1
    }
}
