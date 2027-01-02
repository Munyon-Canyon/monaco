import MonacoAPI

public enum CashOutAmountRule {
    public enum Verdict: Equatable, Sendable {
        case noAmount
        case belowMinimum
        case overSlice
        case sellsWholeSlice
        case ok

        public var maySubmit: Bool {
            switch self {
            case .ok, .sellsWholeSlice: true
            case .noAmount, .belowMinimum, .overSlice: false
            }
        }
    }

    public enum Sale: Equatable, Sendable {
        case all
        case usdc(Int64)

        public var request: Components.Schemas.CashOutRequest {
            switch self {
            case .all: .init(all: true)
            case .usdc(let micros): .init(usdcMicros: String(micros))
            }
        }
    }

    public static let tooSmall = "Too small to cash out"

    public static func verdict(
        enteredMicros: Int64, sliceMicros: Int64, minimumMicros: Int64, holdsShares: Bool = true
    ) -> Verdict {
        if holdsShares, sliceMicros < minimumMicros {
            if enteredMicros == sliceMicros { return .sellsWholeSlice }
            if enteredMicros > sliceMicros { return .overSlice }
            return enteredMicros > 0 ? .belowMinimum : .noAmount
        }
        guard enteredMicros > 0 else { return .noAmount }
        guard enteredMicros <= sliceMicros else { return .overSlice }
        guard enteredMicros >= minimumMicros else { return .belowMinimum }
        return sliceMicros - enteredMicros < minimumMicros ? .sellsWholeSlice : .ok
    }

    public static func sliceIsBelowMinimum(sliceMicros: Int64, minimumMicros: Int64) -> Bool {
        sliceMicros < minimumMicros
    }

    public static func needsLeaveConfirmation(for verdict: Verdict, sliceMicros: Int64, minimumMicros: Int64) -> Bool {
        verdict == .sellsWholeSlice && sliceIsBelowMinimum(sliceMicros: sliceMicros, minimumMicros: minimumMicros)
    }

    public static func leavePrompt(sliceMicros: Int64) -> String {
        "Your share is worth \(UsdAmountFormatter.format(flooredMicros: sliceMicros)). Leave anyway?"
    }

    public static let onlyAllMessage =
        "Your share is worth less than the cash-out minimum, so you can only cash out all of it."

    public static func effectiveMicros(for verdict: Verdict, enteredMicros: Int64, sliceMicros: Int64) -> Int64 {
        switch verdict {
        case .sellsWholeSlice: sliceMicros
        case .ok: enteredMicros
        case .noAmount, .belowMinimum, .overSlice: 0
        }
    }

    public static func sale(for verdict: Verdict, enteredMicros: Int64) -> Sale? {
        switch verdict {
        case .sellsWholeSlice: .all
        case .ok: .usdc(enteredMicros)
        case .noAmount, .belowMinimum, .overSlice: nil
        }
    }

    public static func problem(for verdict: Verdict, minimumMicros: Int64) -> String? {
        verdict == .belowMinimum ? "The minimum is \(UsdAmountFormatter.format(micros: minimumMicros))." : nil
    }

    public static func line(
        for verdict: Verdict, enteredMicros: Int64, sliceMicros: Int64, minimumMicros: Int64, cabalName: String
    ) -> String {
        if let problem = problem(for: verdict, minimumMicros: minimumMicros) { return problem }
        if sliceMicros < minimumMicros { return onlyAllMessage }
        if verdict == .sellsWholeSlice, sliceMicros - enteredMicros >= wholeCentMicros {
            let minimum = UsdAmountFormatter.format(micros: minimumMicros)
            return "That leaves less than \(minimum), so this cashes out all of it"
        }
        return "You have \(CashOutNotice.dollars(sliceMicros)) in \(cabalName)"
    }

    private static let wholeCentMicros: Int64 = 10_000

    public static func submitTitle(for verdict: Verdict, enteredMicros: Int64, sliceMicros: Int64) -> String {
        let micros = effectiveMicros(for: verdict, enteredMicros: enteredMicros, sliceMicros: sliceMicros)
        guard micros > 0 else { return "Cash out" }
        return "Cash out \(CashOutNotice.dollars(micros))"
    }
}
