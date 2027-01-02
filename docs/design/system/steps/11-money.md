# Step 11: Money

- **Screens:** `deposit` `fund` `cashout` `withdraw` `history` `receipt` `moneyfail`
- **State:** Done.

## Parts to reuse

`docs/screens/money.md` describes every state. Later steps can reuse these parts:

- `MoneyFailure` is the full page for money that did not move: what happened, where the money is now, Try again and Get help. Fund, Withdraw and Cash out share it.
- `MonacoDome(isStop:)` and `.monacoStop` are the red mark and the red button. They use the `stop` material already in the tokens.
- Fund, Withdraw and Cash out all sit on `AmountKeypadScreen`. Cash out has no review page now. The facts it showed sit behind the (i) button.
- `AccountActivityRow` gives a History row its title, second line and date column. `ReceiptContent.shareText` is the text that Share receipt sends.

The API has no fee, card digits or wallet address on a receipt, and does not say whether a deposit came by card. Those are left out.
