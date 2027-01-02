# Profile tab


F frames: [10-profile-other-cabals](../design/f/screens/10-profile-other-cabals.png), [10-profile-other](../design/f/screens/10-profile-other.png), [10-profile-own-scrolled](../design/f/screens/10-profile-own-scrolled.png), [10-profile-own](../design/f/screens/10-profile-own.png), [10-season-sheet](../design/f/screens/10-season-sheet.png), [11-invite-sheet](../design/f/screens/11-invite-sheet.png), [11-share-A](../design/f/screens/11-share-A.png), [11-share-B](../design/f/screens/11-share-B.png), [11-share-C](../design/f/screens/11-share-C.png), [11-share-card-vote](../design/f/screens/11-share-card-vote.png), [11-share-sticker-on](../design/f/screens/11-share-sticker-on.png), [11-share-sticker](../design/f/screens/11-share-sticker.png).

Frames: `profx`, `person3`, `followers` and `race` in [layouts.html](../design/layouts/layouts.html). They win over the F frames above.

Pull to refresh, like Home. The cover runs under the status bar. The only round on it is "Settings" (`profile-settings-row`), which opens `SettingsRoute`. The name shows in the bar once it scrolls under it.

| Order | Slot | Shows |
| --- | --- | --- |
| 1 | `ProfileIdentitySlot` | The cover (a Monaco scene picked from the user ID), the 80 pt photo (opens "Your face"), "Edit" (`EditProfileRoute`), the name, "@handle", "12 followers" and "18 following" (each opens the follow list), and the bio. The onboarding nudge sits under it when there is one |
| 2 | `ProfileTabsSlot` | Two tabs. **Portfolio** (default): the profit for the chosen range with its percent, the chart (1H, 1D, 1W, 1M, All), "You and friends" with your place (opens `FriendsRaceRoute`), then your cabals with value, week line, profit and percent, and your invitations. **Posts**: your votes, proposals and replies |

Before the first deposit the profit and the chart are hidden. Cash and Deposit are on Home.

**You and friends** (`FriendsRaceRoute`). You and the people you follow, ranked by profit for 1W, 1M or All: place, photo, name, profit in dollars and percent. Your row reads "You" on a band. The share round (`profile-share-button`, "Share your return") opens the share screen. States: loading rows; "No one to race yet" with "Find friends"; error with "Try again". The drawing's lines are not built, because the API has no history for other people.

**Follow list** (`FollowListRoute`). One page titled with the person's name, with the tabs Followers and Following. Each row has the photo, name, "@handle" and "Follow" or "Following". Your own row reads "You" and has no button.

**Edit profile** (`EditProfileRoute`, new). Pushed from the identity card's name block, the Settings "Edit profile" row and `HandleEditRoute` (the Username field focused). A centred 76 pt photo with a pencil badge, then Name, Username (availability check, the 30-day change cooldown, "Choose a valid username.") and Bio (up to 160 characters, with the helper "Up to 160 characters."). A notice slot reads "Saving…" or "Profile saved.", then a full-width "Save changes", disabled when nothing changed, a field is invalid or a save is in flight. A load failure shows "Couldn't load this view" with "Try again".

**Name step** (`HandleStepView`, `onboarding-handle-step`). The member's face at 112 pt over "Change" (`onboarding-photo`, opens `FacePickerSheet`), "Your name" (`name-step-field`) and "@ Pick a username" (`handle-step-field`). A free username shows a green check in its field, and any other answer shows a line under it (`handle-step-status`). Continue saves the name, then the username. Back signs out (`onboarding-handle-step-sign-out`).

**Notifications step** (`PushStepView`, `onboarding-push-step`). The last first-run step, shown once to a new member while notifications are undecided. The title "Don't miss any action.", three example notifications, "Turn on notifications" (`push-step-turn-on`) and "Not now" (`push-step-not-now`). Either answer also counts for the permission sheet below, so a member is asked once.

**Permission sheet** (`PushPrePromptSheet`, #6554). A half-height sheet over the app that appears once, right after the first committed vote and its toast, while notifications are undecided and the notifications step has not asked. The title "Hear how votes end?", the line "You get the result when a vote closes. That's it.", a sample push card (the cabal's crest with a Monaco app badge, for example "Buy NVDA passed, 5 to 1" / "Mia called it.", "now"), the primary "Turn on notifications" (`push-pre-prompt-turn-on`), and the text buttons "Deliver quietly" (`push-pre-prompt-quietly`, iOS provisional authorization, no system alert, pushes land in Notification Center) and "Not now" (`push-pre-prompt-not-now`; swipe-down counts as Not now). Joining a cabal no longer asks. The Debug harness scenario is `-MonacoProposalSample permissionSheet`.

**Settings** (`SettingsRoute`, #2139, #5571). Drawing: `settings2`. Title "Settings". Your photo, name and "@handle" open Edit profile (`settings-edit-profile`). Then three boxes of rows: "Notifications" (On or Off) and "Privacy"; "Cash" (your cash, opens `BalancesRoute`), "Withdraw" (`WithdrawRoute`) and "History" (`AccountActivityRoute`); "Find friends", "Invite friends", "Get help" (`settings-contact-support`, opens a mail to support@monacolabs.xyz, App Store 1.2) and "Sign out" with a confirm card in place ("Sign out of Monaco?" / "You can sign back in with your existing account. This does not withdraw funds or leave your cabals." with "Sign out" and "Stay signed in"). Footer: app version. States: ready, saving (info notice), error ("Couldn't load this view").

**Notification settings** (`NotificationSettingsRoute`). Drawing: `notifset`. Large title "Notifications". While notifications are off, a row "Notifications are off" with "Turn on" (`settings-notifications-turn-on`), which asks iOS when permission is undecided and opens iOS notification settings otherwise (#2143). While they are on, "Open iPhone Settings". Then two switches, "Votes and trades" (`settings-category-decisions`) and "Replies and mentions" (`settings-category-replies`), each with its switch (`<id>-switch`). They read `GET /v1/me/notification-preferences`. A tap shows the new value at once and saves both with `PUT /v1/me/notification-preferences`; a failed save puts the switch back and shows an error toast. A failed load offers "Try again". The drawing's separate switches for votes closing and money need an API change.

**Privacy** (`PrivacySettingsRoute`). Not drawn. The analytics switch, "View as others", "Blocked people", "Block explorers", "Sign out of all devices" with its confirm card, and a destructive "Delete account" (`DeleteAccountRoute`, #695). Blocked people lists who the viewer blocks (`GET /v1/me/blocks`): avatar, name and "@handle", and "No one blocked" / "People you block show up here." when empty.

**Find friends** (`FriendsRoute`, #663, #2142, #5571). A search box ("Search people by name or handle"), a Discover / Following segmented control (not shown in the first-run contacts step), and person rows (avatar, name, "@handle", chevron). Discover shows search results with a Follow toggle each, or the contacts matches or explainer. Following lists the people the viewer follows, each with a "Following" badge. An info notice reads "Search is explicit. Monaco never follows anyone for you." States: loading skeleton rows; "No people found" with "Clear search"; "You're not following anyone yet"; error with "Try again".

**User profile** (`UserProfileRoute`). The same page as your own, with "Follow" or "Following" in place of "Edit", and a "…" menu with "Share profile", "Report" and "Block". Portfolio shows the profit and percent for the month with no chart, then their cabals with the member count, week line and the share they own. A private profile shows "Performance is private" and no shares. A blocked person shows a notice and "Unblock", with no tabs. On your own profile ("View as others") the button and the menu give way to the notice "This is how your profile appears to others. Your account balances stay private." A banned or deleted user: "Profile not found" with "Find people".

## Where it leads

```text
Profile ┬─ Followers / Following ──▶ FollowListRoute
        ├─ Edit ────────────▶ EditProfileRoute
        ├─ You and friends ─▶ FriendsRaceRoute ── Share ──▶ ShareRoute
        ├─ Cabal row ───────▶ CabalRoute
        ├─ Account activity ▶ AccountActivityRoute
        ├─ Invite friends ──▶ InviteRoute
        ├─ Find friends ────▶ Find friends (#663, search from #2142)
        ├─ View as others ──▶ UserProfileRoute (your own)
        ├─ Withdraw ────────▶ WithdrawRoute
        └─ Settings round ──▶ SettingsRoute ─┬─ Edit profile ──▶ EditProfileRoute
                                             ├─ Notifications ──▶ NotificationSettingsRoute
                                             ├─ Privacy ──▶ PrivacySettingsRoute ─▶ DeleteAccountRoute
                                             ├─ Cash ──▶ BalancesRoute
                                             ├─ Withdraw ──▶ WithdrawRoute
                                             ├─ History ──▶ AccountActivityRoute
                                             ├─ Find friends, Invite friends, Get help
                                             └─ Sign out
```
