import MonacoAPI
import MonacoCore
import SwiftUI

struct ProfileScreen: View {
    static let sections: [any ProfileSection.Type] = [
        ProfileIdentitySlot.self,
        ProfileTabsSlot.self,
    ]

    @Environment(AppEnvironment.self) private var environment
    @Environment(ToastCenter.self) private var toasts
    @Environment(ScreenRefresh.self) private var refresh: ScreenRefresh?
    @State private var portfolio: PortfolioModel?
    @State private var own: OwnProfileModel?
    let sections: [any ProfileSection.Type]

    init(sections: [any ProfileSection.Type] = Self.sections) {
        self.sections = sections
    }

    static func showsLoadFailure(model: OwnProfileModel?) -> Bool {
        model?.phase == .failed && model?.card == nil
    }

    var body: some View {
        content
            .environment(portfolio)
            .environment(own)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .profilePage(title: own?.card?.displayName ?? ProfileTab.title)
            .task {
                let portfolio = preparedPortfolio()
                refresh?.register("profile-portfolio") {
                    await portfolio.load()
                    await portfolio.chart.refresh()
                }
                await withTaskGroup(of: Void.self) { group in
                    group.addTask { await portfolio.load() }
                    group.addTask { await portfolio.observe() }
                    group.addTask { await portfolio.chart.load() }
                    group.addTask { await portfolio.chart.observe() }
                }
            }
            .task(id: environment.viewer?.userID) {
                guard let model = preparedOwn() else { return }
                refresh?.register("profile-own") { await model.load() }
                await withTaskGroup(of: Void.self) { group in
                    group.addTask { await model.load() }
                    group.addTask { await model.observe() }
                }
            }
            .onScreenVisibilityChange { visible in
                portfolio?.setVisible(visible)
                portfolio?.chart.setVisible(visible)
                own?.setVisible(visible)
                if visible, own?.phase == .loaded { Task { await own?.load() } }
            }
            .onChange(of: portfolio?.chart.toast) { _, message in
                guard let message else { return }
                toasts.current = MonacoToast(message: message)
                portfolio?.chart.dismissToast()
            }
            .onChange(of: portfolio?.toast) { _, message in
                guard let message else { return }
                toasts.current = MonacoToast(message: message)
                portfolio?.dismissToast()
            }
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    MonacoGlassButton(
                        icon: .settings, accessibilityLabel: "Settings", style: .quiet, placement: .toolbar
                    ) {
                        environment.navigator.open(SettingsRoute(), in: .profile)
                    }
                    .accessibilityIdentifier("profile-settings-row")
                }
            }
    }

    @ViewBuilder private var content: some View {
        if Self.showsLoadFailure(model: own) {
            ScrollView {
                EmptyState(
                    title: ProfileCopy.failedTitle, message: EditProfileCopy.failedMessage,
                    actionTitle: ProfileCopy.tryAgain, actionIdentifier: "profile-header-error",
                    systemImage: MonacoIcon.offline.symbol
                ) {
                    Task {
                        await own?.load()
                        await portfolio?.load()
                    }
                }
            }
            .monacoCanvas()
        } else if own?.card == nil {
            ProfileLoadingSkeleton(userID: environment.viewer?.userID ?? "")
        } else {
            SectionStack(context: (), sections: sections.map { $0.erased }, spacing: MonacoTheme.Space.m)
        }
    }

    private func preparedOwn() -> OwnProfileModel? {
        guard let userID = environment.viewer?.userID else { return nil }
        if let own, own.userID == userID { return own }
        let created = OwnProfileModel(api: environment.api, hints: environment.hints, viewerID: userID)
        own = created
        return created
    }

    private func preparedPortfolio() -> PortfolioModel {
        if let portfolio { return portfolio }
        let created = PortfolioModel(
            api: environment.api, hints: environment.hints, ranges: LeaderboardRange.cabalPeriods)
        portfolio = created
        return created
    }
}

private struct ProfileLoadingSkeleton: View {
    let userID: String

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: MonacoTheme.Space.m) {
                ProfileIdentitySkeleton(
                    userID: userID, label: "Loading your profile", identifier: "profile-header-loading")
                MonacoFigureSkeleton().padding(.horizontal, MonacoTheme.Space.gutter)
                MonacoPerformanceChartSkeleton(
                    identifier: "profile-chart-loading", ranges: LeaderboardRange.cabalPeriods)
            }
        }
        .monacoCanvas()
    }
}
