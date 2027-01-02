import Foundation

public enum OnboardingCopy {
    public static let namePrompt = "Your name"
    public static let usernamePrompt = "Pick a username"
    public static let changeFace = "Change"
    public static let pushTitle = "Don\u{2019}t miss\nany action."
    public static let pushTurnOn = "Turn on notifications"
    public static let pushNotNow = "Not now"
    public static let continueLabel = "Continue"
    public static let signOut = "Sign out"
    public static let newAccountTitle = "Create a new account?"
    public static let newAccountBody = "If you already have one, sign in with the method you used before."
    public static let createNewAccount = "Create new account"
    public static let signInAnotherWay = "Sign in another way"

    public static let restrictedTitle = "Your account is restricted"
    public static let restrictedBody = "You can still withdraw your balance and cash out of your cabals."
    public static let withdraw = "Withdraw"
    public static let cashOut = "Cash out"
    public static let deleteAccount = "Delete account"

    public static let underReviewNotice = "Your account is under review. You can still withdraw and cash out."

    public static let auditedStrings = [
        namePrompt, usernamePrompt, changeFace, pushTitle, pushTurnOn, pushNotNow, continueLabel, signOut,
        newAccountTitle, newAccountBody, createNewAccount, signInAnotherWay,
        restrictedTitle, restrictedBody, withdraw, cashOut, deleteAccount,
        underReviewNotice,
    ]
}
