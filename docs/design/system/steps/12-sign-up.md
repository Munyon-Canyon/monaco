# Step 12: Sign-up

- **Screens:** `welcome` `phone` `code` `name` `askpush`
- **State:** Done.

## Parts to reuse

`docs/screens/sign-in.md` describes every state. Later steps can reuse these parts:

- `MonacoAskPage` is a page that asks one question: `MonacoAskTitle`, the content, and a dock over `MonacoDockFade`. `MonacoAskNote` is the line under a title.
- `monacoLargeField` is the 56 pt carved pill with a 20 pt font. `monacoWell` is the carved box with the orange ring when focused and the red one when wrong. `MonacoClearButton` empties a field.
- `PhoneNumberField` and `DialCountry` are the country menu and number. Sign-in and the add-number step share them.
- The type roles `ask`, `input` and `code` are in `designs/tokens.json`.
