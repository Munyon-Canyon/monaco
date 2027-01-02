# Sign in

`LoginView` draws the Welcome screen, then one question per page. The pages share `MonacoAskPage`: a 40 pt title, the field, and the button docked above the keyboard. The phone and code pages are one `OTPLoginForm`, so the address, the cooldown and the typed code survive a step change. The journey is [Sign in](../journeys/auth/sign-in.md).

| Page | Top to bottom |
| --- | --- |
| Welcome | `MonacoCoverWall`, three tilted columns of cabal covers that drift and hold still under Reduce Motion. The wordmark 300 pt wide in the centre. The sign-out reason, when set, as an info notice (`signOutReasonNotice`). "Log in" (`welcome-log-in`) and "Sign up" (`welcome-sign-up`): both open the next page, because Privy creates the account on the first code. Debug builds add "Dev: sign in as …" above them |
| What's your number? | A glass back button (`login-back`). The country menu (`phone-country`, `DialCountry`) beside a 56 pt field (`smsPhoneField`) with the placeholder "Phone number" and a clear button. A typed "+" number sets the country. Primary "Continue" (`smsSendCodeButton`). When both methods are on, "Use email" (`login-switch-method`) opens "What's your email?" (`emailAddressField`, `emailSendCodeButton`) |
| Enter the code. | The back button, six code boxes over one text field (`smsCodeField`, `emailCodeField`), and "Resend in 23s", then "Resend code" (`smsResendCodeButton`). The sixth digit submits, so the page has no Continue button |

Back on the code page returns to the address with what was typed kept. Back on the address page returns to Welcome.

| State | Address page | Code page |
| --- | --- | --- |
| Loading | Button "Sending…" and held | A spinner and "Verifying your code…" in place of Resend |
| Empty | The empty field with its placeholder, Continue held | Six empty boxes |
| Error | An address that can't be sent to, or a failed send: a red line under the field (`smsProblem`, `emailProblem`). The first also turns the field's border red | A rejected code: the boxes turn red and clear, over "That code didn't work. Check it, or send a new one." Any other failure: a red line with its message, the digits kept, and "Try again" (`smsVerifyButton`, `emailVerifyButton`) docked |

Privy does not report an expired code apart from a rejected one, so the design's expired state ("That code expired. Request a new one.", warn tone) is not drawn: both show the rejected notice. Draw it when `LoginFailure` gains an `expired` case.
