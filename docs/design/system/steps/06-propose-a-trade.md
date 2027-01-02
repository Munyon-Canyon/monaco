# Step 6: Propose a trade

- **Screens:** `pstock` `pamount2` `why`
- **State:** Done.

## Parts to reuse

`docs/screens/propose.md` describes every state. Later steps can reuse these parts:

- `AmountKeypadScreen` has two forms. Without a `source` it draws the leading form (the close round at the left, the amount large at the left). With a `source` it draws the centred form that the money screens use.
- `MonacoSlideToSend` runs its action once the dome passes 85% of the track. A UI test must drag it with `slideToSend()`, because a tap does not send.
- `.proposeChooser(isPresented:cabalID:)` opens the flow for a known cabal. `ProposeCabalSheet` picks a cabal first.
