import SwiftUI

enum MonacoStepListMetrics {
    static let rowHeight: CGFloat = 84
    static let dome: CGFloat = 44
    static let line: CGFloat = 2
    static let futureOpacity = 0.5
}

struct MonacoStepList<Step: Hashable, Action: View>: View {
    let steps: [Step]
    let done: Set<Step>
    let current: Step?
    let title: (Step) -> String
    @ViewBuilder let action: (Step) -> Action

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        VStack(spacing: 0) {
            ForEach(Array(steps.enumerated()), id: \.element) { index, step in
                row(step, number: index + 1)
                    .frame(minHeight: MonacoStepListMetrics.rowHeight)
                    .background(alignment: .leading) { line(isFirst: index == 0, isLast: step == steps.last) }
            }
        }
    }

    private func row(_ step: Step, number: Int) -> some View {
        let isDone = done.contains(step)
        let isFuture = !isDone && step != current
        let layout =
            dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: MonacoTheme.Space.s))
            : AnyLayout(HStackLayout(spacing: MonacoTheme.Space.m))
        return HStack(spacing: MonacoTheme.Space.m) {
            MonacoDome(size: MonacoStepListMetrics.dome, isGo: isDone) {
                if isDone {
                    Image(monaco: .check).font(.system(size: 15, weight: .semibold))
                } else {
                    Text("\(number)").font(.system(size: 17, weight: .semibold))
                }
            }
            .opacity(isFuture ? MonacoStepListMetrics.futureOpacity : 1)
            .background(MonacoTheme.canvas, in: Circle())
            .accessibilityHidden(true)
            layout {
                Text(title(step))
                    .font(MonacoTheme.Typo.title2)
                    .foregroundStyle(isDone ? MonacoTheme.secondaryText : MonacoTheme.primaryText)
                    .opacity(isFuture ? MonacoStepListMetrics.futureOpacity : 1)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .accessibilityValue(isDone ? "Done" : isFuture ? "Later" : "Next")
                if step == current { action(step) }
            }
        }
    }

    private func line(isFirst: Bool, isLast: Bool) -> some View {
        VStack(spacing: 0) {
            Rectangle().fill(isFirst ? Color.clear : MonacoTheme.hairline)
            Rectangle().fill(isLast ? Color.clear : MonacoTheme.hairline)
        }
        .frame(width: MonacoStepListMetrics.line)
        .padding(.leading, (MonacoStepListMetrics.dome - MonacoStepListMetrics.line) / 2)
    }
}
