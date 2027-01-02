import Foundation
import XCTest

final class PrivateDataMaskTests: XCTestCase {
    static let requiredMasks: [String: Int] = [
        "apps/mobile/Monaco/Design/CabalCover.swift": 1,
        "apps/mobile/Monaco/Design/MonacoAmountEntry.swift": 4,
        "apps/mobile/Monaco/Design/MonacoAvatar.swift": 1,
        "apps/mobile/Monaco/Design/MonacoFigure.swift": 5,
        "apps/mobile/Monaco/Design/MonacoBoardRow.swift": 1,
        "apps/mobile/Monaco/Design/MonacoList.swift": 1,
        "apps/mobile/Monaco/Design/MonacoMenuRow.swift": 1,
        "apps/mobile/Monaco/Design/MonacoMoney.swift": 5,
        "apps/mobile/Monaco/Design/MonacoTextField.swift": 2,
        "apps/mobile/Monaco/Design/MonacoWalletAddressText.swift": 1,
        "apps/mobile/Monaco/Design/OutcomeView.swift": 1,
        "apps/mobile/Monaco/Design/ReceiptLine.swift": 1,
        "apps/mobile/Monaco/Features/Auth/OTPCodeField.swift": 1,
        "apps/mobile/Monaco/Features/Auth/OTPLoginForm.swift": 1,
        "apps/mobile/Monaco/Features/Comments/CommentComposer.swift": 1,
        "apps/mobile/Monaco/Features/Comments/CommentQuote.swift": 1,
        "apps/mobile/Monaco/Features/Comments/CommentRow.swift": 2,
        "apps/mobile/Monaco/Features/Deposit/DepositView.swift": 1,
        "apps/mobile/Monaco/Features/Deposit/FundCabalScreen.swift": 2,
        "apps/mobile/Monaco/Features/Deposit/GroupCashView.swift": 1,
        "apps/mobile/Monaco/Features/Deposit/MoneyOutcome.swift": 1,
        "apps/mobile/Monaco/Features/Comments/ReplySheetQuote.swift": 1,
        "apps/mobile/Monaco/Features/Feed/FeedPeople.swift": 1,
        "apps/mobile/Monaco/Features/Feed/FeedPost.swift": 2,
        "apps/mobile/Monaco/Features/Feed/FeedTradeBox.swift": 2,
        "apps/mobile/Monaco/Features/Feed/PostScreen.swift": 2,
        "apps/mobile/Monaco/Features/Friends/FriendsPersonRow.swift": 1,
        "apps/mobile/Monaco/Features/Friends/FriendsRace.swift": 1,
        "apps/mobile/Monaco/Features/Groups/CabalHoldingParts.swift": 1,
        "apps/mobile/Monaco/Features/Groups/CabalMemberRow.swift": 1,
        "apps/mobile/Monaco/Features/Groups/CabalTreasuryTab.swift": 3,
        "apps/mobile/Monaco/Features/Groups/CabalSlots/CabalActivitySlot.swift": 1,
        "apps/mobile/Monaco/Features/Groups/CabalSlots/CabalPotSlot.swift": 1,
        "apps/mobile/Monaco/Features/Groups/CabalSlots/CabalTradesSlot.swift": 1,
        "apps/mobile/Monaco/Features/Groups/CabalSlots/CabalActionsSlot.swift": 1,
        "apps/mobile/Monaco/Features/Groups/CabalTransactionView.swift": 1,
        "apps/mobile/Monaco/Features/Groups/ChatMentionPicker.swift": 1,
        "apps/mobile/Monaco/Features/Groups/ChatMessageText.swift": 1,
        "apps/mobile/Monaco/Features/Groups/ChatThreadView.swift": 1,
        "apps/mobile/Monaco/Features/Groups/GroupChatParts.swift": 1,
        "apps/mobile/Monaco/Features/Groups/GroupChatRowView.swift": 1,
        "apps/mobile/Monaco/Features/Groups/InviteMemberView.swift": 1,
        "apps/mobile/Monaco/Features/Groups/MembersView.swift": 1,
        "apps/mobile/Monaco/Features/Home/BalancesView.swift": 4,
        "apps/mobile/Monaco/Features/Notifications/CatchUpRows.swift": 1,
        "apps/mobile/Monaco/Features/Onboarding/HandleStepView.swift": 2,
        "apps/mobile/Monaco/Features/Onboarding/PhoneStepView.swift": 2,
        "apps/mobile/Monaco/Features/Profile/DisplayNameField.swift": 1,
        "apps/mobile/Monaco/Features/Profile/FollowListView.swift": 1,
        "apps/mobile/Monaco/Features/Profile/InviteView.swift": 2,
        "apps/mobile/Monaco/Features/Profile/ProfileCabalRow.swift": 1,
        "apps/mobile/Monaco/Features/Profile/ProfileIdentity.swift": 3,
        "apps/mobile/Monaco/Features/Profile/ProfileTabs.swift": 1,
        "apps/mobile/Monaco/Features/Proposals/ProposalCard.swift": 2,
        "apps/mobile/Monaco/Features/Proposals/ProposalHero.swift": 1,
        "apps/mobile/Monaco/Features/Proposals/ProposalListRow.swift": 1,
        "apps/mobile/Monaco/Features/Proposals/ProposePotTotalRow.swift": 1,
        "apps/mobile/Monaco/Features/Proposals/ProposeReviewScreen.swift": 1,
        "apps/mobile/Monaco/Features/Redeem/CashOutView.swift": 2,
        "apps/mobile/Monaco/Features/Referrals/ReferralCodeSheet.swift": 1,
        "apps/mobile/Monaco/Features/Settings/AccountActivityView.swift": 1,
        "apps/mobile/Monaco/Features/Settings/BlockedPeopleRoute.swift": 1,
        "apps/mobile/Monaco/Features/Settings/DeleteAccountView.swift": 1,
        "apps/mobile/Monaco/Features/Settings/ReceiptView.swift": 2,
        "apps/mobile/Monaco/Features/Settings/SettingsView.swift": 2,
        "apps/mobile/Monaco/Features/Settings/WithdrawScreen.swift": 1,
    ]

    static let pausedFiles = [
        "apps/mobile/Monaco/Features/Auth/OTPLoginForm.swift",
        "apps/mobile/Monaco/Features/Onboarding/PhoneStepView.swift",
    ]

    private static let maskPattern = #"\.monacoPrivate(?:Figure)?\(|\.moneyFigure\(|isPrivate: true"#

    func testEveryKnownMoneyAndIdentityViewKeepsItsMask() throws {
        let regex = try NSRegularExpression(pattern: Self.maskPattern)
        var missing: [String] = []
        for (path, minimum) in Self.requiredMasks.sorted(by: { $0.key < $1.key }) {
            let source = try RepoTree.read(path)
            let found = regex.numberOfMatches(in: source as String, range: NSRange(location: 0, length: source.length))
            if found < minimum { missing.append("\(path) has \(found) of \(minimum) masks") }
        }
        XCTAssertTrue(missing.isEmpty, "a money or identity view lost its mask modifier: \(missing)")
    }

    func testTheSignInCodeScreensPauseSessionReplay() throws {
        for path in Self.pausedFiles {
            let source = try RepoTree.read(path)
            XCTAssertTrue((source as String).contains(".pausesSessionReplay("), "\(path) must pause replay")
        }
    }
}
