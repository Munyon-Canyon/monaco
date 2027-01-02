#if DEBUG
import MonacoCore
import ObjectiveC
import SwiftUI
import Synchronization
import UIKit
import os

@MainActor
enum SampleDelay {
    private(set) static var pending = 0

    static func sleep(for duration: Duration) async {
        pending += 1
        defer { pending -= 1 }
        try? await Task.sleep(for: duration)
    }
}

@MainActor
enum ScreenSheet {
    private static let settleLimit = 5.0
    private static let stillFrames = 5

    private struct Failure: Error, CustomStringConvertible {
        let description: String
    }

    static func isRequested() -> Bool {
        ProcessInfo.processInfo.arguments.contains("-MonacoSheetOnly")
    }

    static func run() async {
        let launched = ProcessInfo.processInfo.arguments
        guard let only = LaunchArguments.value(after: "-MonacoSheetOnly", in: launched),
            let out = LaunchArguments.value(after: "-MonacoSheetOut", in: launched),
            let manifest = LaunchArguments.value(after: "-MonacoSheetManifest", in: launched)
        else { fatalError("needs -MonacoSheetOnly, -MonacoSheetOut and -MonacoSheetManifest") }
        let folder = URL(filePath: out)
        var report = ""
        func record(_ line: String) {
            AppLogger.diagnostics.notice("sheet: \(line, privacy: .public)")
            report += "sheet: \(line)\n"
            try? Data(report.utf8).write(to: folder.appending(path: "results.txt"))
        }
        var drawn = 0
        var failed = 0
        do {
            let name = try Regex(only)
            LaunchArguments.install()
            for screen in try screens(in: manifest) where try name.firstMatch(in: screen.name) != nil {
                let start = Date()
                do {
                    let (png, settled) = try await draw(arguments: screen.arguments)
                    try png.write(to: folder.appending(path: "\(screen.name).png"))
                    let took = String(format: "%.2f", Date().timeIntervalSince(start))
                    record("\(screen.name) \(took)s\(settled ? "" : " still moving")")
                    drawn += 1
                } catch {
                    record("error: \(screen.name): \(error)")
                    failed += 1
                }
            }
        } catch {
            record("error: \(error)")
            failed += 1
        }
        record("\(drawn) drawn, \(failed) failed")
        exit(0)
    }

    private static func screens(in path: String) throws -> [(name: String, arguments: [String])] {
        try String(contentsOfFile: path, encoding: .utf8).split(separator: "\n").compactMap { line in
            let words = line.prefix { $0 != "#" }.split(separator: " ").map(String.init)
            return words.first.map { ($0, Array(words.dropFirst())) }
        }
    }

    private static func draw(arguments: [String]) async throws -> (png: Data, settled: Bool) {
        LaunchArguments.current.withLock { $0 = ["Monaco"] + arguments + [SampleHarnessRegistry.actArgument] }
        defer { LaunchArguments.current.withLock { $0 = nil } }
        let defaults = UserDefaults.standard
        if let bundle = Bundle.main.bundleIdentifier { defaults.removePersistentDomain(forName: bundle) }
        MarketsSampleCatalog.uninstall()
        let launchDomain = defaults.volatileDomain(forName: UserDefaults.argumentDomain)
        defer { defaults.setVolatileDomain(launchDomain, forName: UserDefaults.argumentDomain) }
        defaults.setVolatileDomain(
            launchDomain.merging(LaunchArguments.defaults(arguments)) { $1 }, forName: UserDefaults.argumentDomain)

        let scenes = UIApplication.shared.connectedScenes
        guard let scene = scenes.compactMap({ $0 as? UIWindowScene }).first,
            let auth = PrivyAuthService.processInstance
        else { throw Failure(description: "the app has no window scene or no auth service") }
        guard debugHarnessRoot(auth: auth) != nil else {
            throw Failure(description: "no sample screen reads \(arguments)")
        }
        let marker = FileManager.default.temporaryDirectory.appending(path: "monaco-sample-drawn")
        try? FileManager.default.removeItem(at: marker)
        let window = window(arguments: arguments, auth: auth, in: scene)
        defer {
            window.isHidden = true
            window.rootViewController = nil
        }

        let deadline = Date().addingTimeInterval(settleLimit)
        var last = Data()
        var same = 0
        while Date() < deadline, same < stillFrames {
            try await Task.sleep(for: .milliseconds(100))
            guard SampleDelay.pending == 0, FileManager.default.fileExists(atPath: marker.path) else {
                same = 0
                continue
            }
            let next = try pixels(of: picture(of: window, scale: 1))
            same = next == last ? same + 1 : 0
            last = next
        }
        guard FileManager.default.fileExists(atPath: marker.path) else {
            throw Failure(description: "the sample screen never appeared")
        }
        guard SampleDelay.pending == 0 else {
            throw Failure(description: "the sample action did not finish")
        }
        guard let png = try picture(of: window, scale: 3).pngData() else {
            throw Failure(description: "the picture has no data")
        }
        return (png, same == stillFrames)
    }

    private static func window(arguments: [String], auth: PrivyAuthService, in scene: UIWindowScene) -> UIWindow {
        let app = AppEnvironment(auth: auth, hints: SampleSilentHints())
        let window = UIWindow(windowScene: scene)
        window.rootViewController = UIHostingController(
            rootView: ContentView()
                .environment(app)
                .environment(app.sessionStore)
                .environmentObject(auth)
                .environment(\.analytics, app.analytics)
                .environment(\.scrubSelectionPersists, arguments.contains("-MonacoScrubHolds"))
                .environment(
                    \.monacoReduceTransparencyOverride,
                    UserDefaults.standard.bool(forKey: "MonacoReduceTransparency")
                )
                .font(.monaco(17, relativeTo: .body))
                .tint(MonacoTheme.ink)
                .environment(\._accessibilityReduceMotion, true)
                .environment(\.scenePhase, .active)
        )
        if let size = LaunchArguments.value(after: "-UIPreferredContentSizeCategoryName", in: arguments) {
            window.traitOverrides.preferredContentSizeCategory = UIContentSizeCategory(rawValue: size)
        }
        if let style = LaunchArguments.value(after: "-AppleInterfaceStyle", in: arguments) {
            window.overrideUserInterfaceStyle = style == "Dark" ? .dark : .light
        }
        if let width = LaunchArguments.value(after: "-MonacoSheetWidth", in: arguments).flatMap(Double.init) {
            window.frame.size.width = width
        }
        window.makeKeyAndVisible()
        return window
    }

    private static func picture(of window: UIWindow, scale: CGFloat) throws -> UIImage {
        let format = UIGraphicsImageRendererFormat()
        format.scale = scale
        var isComplete = false
        let image = UIGraphicsImageRenderer(bounds: window.bounds, format: format).image { _ in
            isComplete = window.drawHierarchy(in: window.bounds, afterScreenUpdates: true)
        }
        guard isComplete else { throw Failure(description: "the window did not draw") }
        return image
    }

    private static func pixels(of image: UIImage) throws -> Data {
        guard let data = image.cgImage?.dataProvider?.data else {
            throw Failure(description: "the picture has no pixels")
        }
        return data as Data
    }
}

private enum LaunchArguments {
    nonisolated static let current = Mutex<[String]?>(nil)

    static func install() {
        let getter = #selector(getter: ProcessInfo.arguments)
        guard let method = class_getInstanceMethod(type(of: ProcessInfo.processInfo), getter) else { return }
        let launched = ProcessInfo.processInfo.arguments
        let answer: @convention(block) (ProcessInfo) -> NSArray = { _ in
            (current.withLock { $0 } ?? launched) as NSArray
        }
        method_setImplementation(method, imp_implementationWithBlock(answer))
    }

    static func value(after flag: String, in arguments: [String]) -> String? {
        guard let index = arguments.firstIndex(of: flag), index + 1 < arguments.count else { return nil }
        return arguments[index + 1]
    }

    static func defaults(_ arguments: [String]) -> [String: Any] {
        var found: [String: Any] = [:]
        for (flag, value) in zip(arguments, arguments.dropFirst()) where flag.hasPrefix("-") && !value.hasPrefix("-") {
            found[String(flag.dropFirst())] = value
        }
        return found
    }
}
#endif
