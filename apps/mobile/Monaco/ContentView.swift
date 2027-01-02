import SwiftUI

struct ContentView: View {
    @EnvironmentObject private var auth: PrivyAuthService
    @State private var toasts = ToastCenter()
    @State private var tabsHostToasts = false
    #if DEBUG
    @State private var drawsSheet = ScreenSheet.isRequested()
    #endif

    var body: some View {
        root
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .monacoRootAppearance()
            .onAppear { MonacoLaunchTrace.markFirstFrame() }
            .monacoToastCenter(toasts, isEnabled: !tabsHostToasts)
            .onPreferenceChange(TabToastHostKey.self) { tabsHostToasts = $0 }
            .environment(toasts)
    }

    @ViewBuilder
    private var root: some View {
        #if DEBUG
        if drawsSheet {
            Color.clear.task { await ScreenSheet.run() }
        } else if let screen = debugHarnessRoot(auth: auth) {
            screen
        } else {
            AuthGateView(auth: auth)
        }
        #else
        AuthGateView(auth: auth)
        #endif
    }
}

#Preview {
    ContentView()
        .environmentObject(PrivyAuthService())
}
