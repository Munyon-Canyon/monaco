public enum ProfileCopy {
    public static let apyInfoTitle = CabalYield.apy
    public static let apyInfo = CabalYield.fundNote
    public static let failedTitle = "Couldn\u{2019}t load this view"
    public static let tryAgain = "Try again"

    public static func ordinal(_ n: Int) -> String {
        let suffix =
            if (11...13).contains(n % 100) {
                "th"
            } else {
                switch n % 10 {
                case 1: "st"
                case 2: "nd"
                case 3: "rd"
                default: "th"
                }
            }
        return "\(n)\(suffix)"
    }
}
