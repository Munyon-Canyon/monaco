import MonacoAPI
import MonacoCore
import SwiftUI

struct RestrictedAccountView: View {
    @Environment(AppEnvironment.self) private var environment

    var body: some View {
        NavigationStack {
            MonacoAskPage(title: OnboardingCopy.restrictedTitle) {
                MonacoAskNote(OnboardingCopy.restrictedBody)
            } dock: {
                NavigationLink(value: AnyAppRoute(WithdrawRoute())) {
                    Text(OnboardingCopy.withdraw)
                }
                .buttonStyle(.monacoPrimary)
                .accessibilityIdentifier("restricted-withdraw")
                NavigationLink(value: AnyAppRoute(RestrictedCashOutRoute())) {
                    Text(OnboardingCopy.cashOut)
                }
                .buttonStyle(.monacoSecondary)
                .accessibilityIdentifier("restricted-cash-out")
                NavigationLink(value: AnyAppRoute(DeleteAccountRoute())) {
                    Text(OnboardingCopy.deleteAccount)
                }
                .buttonStyle(.monacoText)
                .accessibilityIdentifier("restricted-delete-account")
                MonacoQuietAction(title: OnboardingCopy.signOut) {
                    Task { await environment.signOut() }
                }
                .accessibilityIdentifier("restricted-sign-out")
            }
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("restrictedAccountView")
            .navigationDestination(for: AnyAppRoute.self) { $0.destination() }
        }
    }
}

private nonisolated struct RestrictedCashOutRoute: AppRoute {
    @MainActor func destination() -> some View {
        RestrictedCashOutView()
    }
}

private struct RestrictedCashOutView: View {
    @Environment(AppEnvironment.self) private var environment
    @State private var model: DeleteAccountModel?

    var body: some View {
        ScrollView {
            content
                .padding(.vertical, MonacoTheme.Space.m)
        }
        .monacoCanvas()
        .navigationTitle(OnboardingCopy.cashOut)
        .navigationBarTitleDisplayMode(.inline)
        .onAppear {
            let model = preparedModel()
            Task { await model.load() }
        }
    }

    @ViewBuilder private var content: some View {
        switch model?.state ?? .loading {
        case .idle, .loading:
            MonacoRowSkeleton(rows: 2, markShape: .tile)
        case .failed:
            MonacoErrorRow(thing: "your cabals", identifier: "restricted-cash-out-error") {
                Task { await model?.load() }
            }
        case .loaded(let checklist):
            if checklist.slices.isEmpty {
                EmptyState(title: AccountCopy.noCabalMoney)
            } else {
                CabalSliceList(slices: checklist.slices)
            }
        }
    }

    private func preparedModel() -> DeleteAccountModel {
        if let model { return model }
        let created = DeleteAccountModel(api: environment.api)
        model = created
        return created
    }
}
