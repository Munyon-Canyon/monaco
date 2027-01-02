import MonacoCore
import SwiftUI

struct PushStepView: View {
    let prompt: PushPrePrompt
    let onDone: () -> Void

    @State private var isReady = false
    @State private var isAsking = false

    var body: some View {
        MonacoAskPage(title: OnboardingCopy.pushTitle) {
            VStack(spacing: MonacoTheme.Space.sm) {
                PushExampleRow(title: "Priya wants to buy NVDA", message: "AC Capital · 4h to vote", time: "now") {
                    Image(MonacoCharacter.priya.imageName).resizable().clipShape(Circle())
                }
                PushExampleRow(title: "It passed", message: "Bought NVDA, $400", time: "4h") {
                    Image(MonacoWorldScene(index: 25).imageName)
                        .resizable()
                        .scaledToFill()
                        .frame(width: PushExampleRow<EmptyView>.art, height: PushExampleRow<EmptyView>.art)
                        .clipShape(
                            RoundedRectangle(
                                cornerRadius: PushExampleRow<EmptyView>.art * MonacoTheme.Radius.squircleFraction,
                                style: .continuous))
                }
                PushExampleRow(title: "Rex replied", message: "What if they miss?", time: "5h") {
                    Image(MonacoCharacter.rex.imageName).resizable().clipShape(Circle())
                }
            }
            .padding(.top, MonacoTheme.Space.s)
        } dock: {
            Button(OnboardingCopy.pushTurnOn) {
                isAsking = true
                Task {
                    await prompt.turnOn()
                    onDone()
                }
            }
            .buttonStyle(.monacoPrimary)
            .disabled(isAsking)
            .accessibilityIdentifier("push-step-turn-on")
            MonacoQuietAction(title: OnboardingCopy.pushNotNow) {
                prompt.notNow()
                onDone()
            }
            .disabled(isAsking)
            .accessibilityIdentifier("push-step-not-now")
        }
        .opacity(isReady ? 1 : 0)
        .monacoCanvas()
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("onboarding-push-step")
        .task {
            if await prompt.isUnasked() { isReady = true } else { onDone() }
        }
    }
}

private struct PushExampleRow<Art: View>: View {
    static var art: CGFloat { 40 }

    let title: String
    let message: String
    let time: String
    @ViewBuilder let picture: Art

    var body: some View {
        HStack(spacing: MonacoTheme.Space.sm) {
            picture.frame(width: Self.art, height: Self.art)
            VStack(alignment: .leading, spacing: 0) {
                Text(title).font(MonacoTheme.Typo.bodyStrong)
                Text(message).font(MonacoTheme.Typo.subhead)
            }
            .foregroundStyle(MonacoTheme.ink)
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, alignment: .leading)
            Text(time)
                .font(MonacoTheme.Typo.subhead)
                .foregroundStyle(MonacoTheme.secondaryText)
                .frame(maxHeight: .infinity, alignment: .top)
        }
        .fixedSize(horizontal: false, vertical: true)
        .padding(MonacoTheme.Space.sm)
        .monacoMaterial(.glass, in: RoundedRectangle(cornerRadius: MonacoTheme.Radius.card, style: .continuous))
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Example notification. \(title). \(message)")
    }
}
