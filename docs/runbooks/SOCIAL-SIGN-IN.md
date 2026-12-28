# Sign in with Google and Apple (OAuth): how it works, what is configured, how to continue

Start here to work on social sign-in (issue #12). Two guides hold the steps and
are not repeated below:

- Server variables: [DEPLOYMENT.md, Step 9.5](../DEPLOYMENT.md).
- App build variables, signing keys, phone checks: [frontend/docs/SOCIAL_SIGN_IN.md](../../frontend/docs/SOCIAL_SIGN_IN.md).

This file contains IDs and fingerprints, which are public by design. Secrets
are only named, with the place they live in.

## 1. State (2026-12-28)

| | Server | App | Tried on a phone |
|---|---|---|---|
| Google, Android, customer app | on in production | on since 3.0.0+85 | yes, by the owner: account made, customer home opened |
| Google, Android, Console | in code | in code, Google Cloud is ready | no |
| Employees | in code, unused | no button, by the owner's decision of 2026-12-28 | no |
| Google, iPhone | on in production | off (shown only together with Apple) | no |
| Apple, iPhone | off, `503 social_disabled` | off | no |

Apple is built and its Apple Developer setup is done, but it has never been
enabled and no real Apple account has signed in. [Section 7](#7-turning-apple-on)
has the steps.

On an iPhone both providers are in the customer app only, and Apple is not
offered on Android.

The Employees app has no such button: only an owner can add staff, so it looked
like a sign-up that nobody may use. Staff sign in with their email address and
password. The server rules for it below stay, for the one build that still had
the button. To bring it back, change `SocialSignIn.offered` in the app; its Google
Cloud clients are kept.

### Which account an app makes

Each app makes its own kind of account (ADR-0030). One email address is one
account with one role.

| App (`X-App-Client`) | New Google or Apple user | Existing account of that app | Existing account of another app |
|---|---|---|---|
| Waddify (`customer`, or no header) | customer | signs in | "This account is for another app", names the right one |
| Console (`console`) | owner, KYC pending | signs in | same |
| Employees (`employees`) | refused, `403 social_no_account`: owners add their staff (ADR-0001) | signs in | same |

The header is only what the app claims, so it can never give more than the
ordinary sign-up does: a customer, or an owner who still has to be approved. The
role is fixed in the first step and kept in the ticket. It never changes an
existing account. Console staff and admins are not in `users` and cannot be made
or signed in this way.

## 2. The flow

```mermaid
sequenceDiagram
    participant App
    participant P as Google / Apple
    participant Auth as auth-service
    App->>P: open the provider's own sheet
    P-->>App: ID token (Apple: also a one-time code)
    App->>Auth: POST /auth/social/login
    Auth->>P: public keys (cached), Apple: exchange the code
    alt identity already linked, or the provider runs the mailbox of an existing account
        Auth-->>App: session token
    else existing account, any other mailbox
        Auth-->>App: code_required + ticket (a code is mailed)
        App->>Auth: POST /auth/social/complete {ticket, otp}
        Auth-->>App: session token
    else new customer or owner
        Auth-->>App: signup_required + ticket
        App->>Auth: POST /auth/social/complete {ticket, username, phone}
        Auth-->>App: session token
    end
```

- The app never holds a client secret, and there is no redirect URL: the phone's
  own sheet returns the token.
- The session token is the one a password sign-in gives. The provider replaces
  both the password and the 2-step code.
- "The provider runs the mailbox" means Gmail and Google Workspace for Google,
  and iCloud, me, mac and Hide My Email addresses for Apple. Any other address
  was only checked once in the past, so linking it to an existing account needs
  one mailed code.
- An account without a password confirms deletion, an email change and turning
  2-step off with a fresh sign-in (`social` in the body instead of `password`).

What the server checks on every ID token (`internal/social/social.go`): RS256
signature against the provider's keys, issuer, exactly one audience and it is
ours, expiry, issued at most 10 minutes ago, never used before. A ticket lives
15 minutes and allows 10 tries.

## 3. Scopes and data

| | Google | Apple |
|---|---|---|
| Scopes | none added by us: the sign-in default, name, email and profile picture | `email`, `fullName` |
| Access to the user's Google or Apple data | none. We ask for no access token | none |
| Read by the server | `sub`, `email`, `email_verified`, `hd`, `name` | `sub`, `email`, `email_verified`, `is_private_email`; the name comes from the app, the first time only |
| Ignored | picture and everything else in the token | everything else |

What we keep, in `users` (MongoDB):

| Field | Content |
|---|---|
| `email` | the address from the provider (for Hide My Email, Apple's relay address) |
| `username`, `phone` | what the user confirms or types; the provider's name is only a suggestion |
| `social_identities[]` | `key` (`google:<sub>` or `apple:<sub>`, unique over all users), `provider`, `linked_at` |
| `social_identities[].refresh_token` | Apple only, encrypted with `OTP_AES_KEY`. Its one use is revoking the link when the account is erased |

Redis holds the hash of each used token (20 minutes) and the open ticket (15
minutes). ID tokens are not stored. When an account is erased, 30 days after the
request, all of this goes with it, and Apple's token is revoked first. If Apple
cannot be reached, the erase waits up to 72 hours, then goes ahead.

Asking for one more scope changes the Google consent screen and may need
Google's review, and the store privacy forms have to be updated.

## 4. What is configured, and where

**Google Cloud**, project `quick-delivery-507416`, Google Auth Platform. Audience:
External, status Testing.

| Client | For | ID or SHA-1 |
|---|---|---|
| Web, `Waddify server` | the audience of every token; server and app use this ID | `172254376657-mn2sr6hr3n6taagip4fg0mvi1bvui53s.apps.googleusercontent.com` |
| iOS | `app.waddify` | `172254376657-ofm5604m2g32o3ia5th2a2i1fs4ng463.apps.googleusercontent.com` |
| `Waddify Android (Play)` | `app.waddify`, Play's app-signing key | `D4:5B:CB:D1:10:65:88:6E:52:E0:C9:1F:FB:87:97:93:42:76:2F:9A` |
| `Waddify Android (Play, first key)` | same, Play's previous key | `D2:47:80:D9:87:23:45:20:97:E6:27:AD:16:DE:2A:44:EF:41:52:8E` |
| `Waddify Android (APK, upload key)` | same, the APKs of `build-apk.yml` | `0A:DB:B6:E8:F3:CD:F3:EA:50:D8:FF:C4:A1:12:D7:59:AF:AE:10:0C` |
| `Waddify Console Android (Play)` | `app.waddify.console`, Play's key | `5D:EA:74:7C:72:C4:69:DE:15:9B:BE:5C:96:03:AD:FD:18:2A:0E:A5` |
| `Waddify Console Android (Play, first key)` | same, Play's previous key | `44:A4:4F:00:EC:94:91:B0:15:27:52:CA:40:59:6C:F4:AA:B4:28:2F` |
| `Waddify Console Android (APK, upload key)` | same, `build-apk.yml` | the upload key above |
| `Waddify Employees Android (Play)` | `app.waddify.employees`, Play's key | `7F:90:0A:43:34:D3:1E:0D:8E:13:E6:AB:41:E3:56:35:A5:A0:00:4D` |
| `Waddify Employees Android (Play, first key)` | same, Play's previous key | `23:BC:6A:FC:D8:0D:09:A8:9F:64:E2:09:73:B4:8E:BA:43:2D:97:36` |
| `Waddify Employees Android (APK, upload key)` | same, `build-apk.yml` | the upload key above |
| Android, trial | `app.waddify.trial`, builds for the laptop server | in the console |

An Android client only has to exist: its ID is used nowhere. The web client has a
secret that nothing here needs.

**Apple Developer**: Team ID `D77HT9ZH22`, App ID `app.waddify` with *Sign In with
Apple*, key ID `95YR4RSB4A`.

**Our side**

| Where | Name | Now |
|---|---|---|
| `/home/deploybot/.env` on the VM | `GOOGLE_SIGN_IN_CLIENT_IDS` | set to the web client ID |
| same | `APPLE_SIGN_IN_BUNDLE_ID`, `_TEAM_ID`, `_KEY_ID`, `_KEY_P8_B64` (**secret**) | not set |
| `quick-delivery-mobile`, Actions variables | `GOOGLE_SERVER_CLIENT_ID` | set to the web client ID |
| same | `GOOGLE_IOS_CLIENT_ID`, `APPLE_SIGN_IN` | not set |
| same, Actions secrets | `ANDROID_UPLOAD_KEYSTORE_B64` and its passwords (**secret**) | set; a new upload key needs a new Android client |

The Apple `.p8` file (**secret**) is with the owner. Apple hands it out once, so
it belongs in the owner's password manager. If it is lost, make a new key.

## 5. Where the code is

| Part | Path |
|---|---|
| Token checks, Apple's endpoints | `services/auth-service/internal/social/` (fake provider for tests: `socialtest/`) |
| Endpoints, tickets, linking, confirmation, revoking | `services/auth-service/internal/handlers/social.go` |
| Unique index, lookups, encryption | `services/auth-service/internal/store/social.go` |
| Variables and their checks at startup | `loadSocialSignIn` in `services/auth-service/internal/config/config.go` |
| The phone's sheets, which providers a build offers | `frontend/lib/services/social_sign_in.dart` |
| Buttons, code page, signup page | `frontend/lib/features/auth/` (`widgets/social_buttons.dart`, `social_code_page.dart`, `social_signup_page.dart`) |
| Confirming with the provider | `frontend/lib/features/account/social_confirm.dart` |
| iOS entitlement and URL scheme | `frontend/fastlane/Fastfile`, `frontend/ios/Runner/Runner-customer.entitlements` |

The design decisions are in the worklog [SOCIAL-SIGN-IN](../worklog/SOCIAL-SIGN-IN.md).

## 6. When it does not work

| What you see | Cause |
|---|---|
| No button | It is the Employees app, the build has no client ID, or it is an iPhone build of another app than the customer one or without `APPLE_SIGN_IN` |
| The Google sheet closes as if cancelled | The key that signed this build has no Android client. `adb logcat` shows it. Compare `apksigner verify --print-certs <apk>` with the table above |
| `503 social_disabled` | The provider's variables did not reach `auth-service` |
| `401 social_token_invalid` | Wrong audience (the app and the server must use the same web client ID), a token older than 10 minutes or used twice, or a wrong clock. The service log has the reason |
| `403 social_email_missing` | The provider gave no verified address |
| `403 social_no_account` | The Employees app, and no staff account has this address |
| `400 unknown X-App-Client` | The header names no app |
| `auth-service` stops at startup with `config: ..._SIGN_IN_...` | A malformed value, or only some of the four Apple ones |
| `APPLE_REVOKE_FAILED` security event | An account was erased while Apple refused or could not be reached |

A quick check from outside is at the end of Step 9.5: a made-up token must
answer `401 social_token_invalid`.

## 7. Turning Apple on

Done already: *Sign In with Apple* on the App ID, the key, and the iOS signing
setup run (new provisioning profiles).

1. **Server, by the owner.** Put the four `APPLE_SIGN_IN_*` variables in
   `/home/deploybot/.env` as in [Step 9.5](../DEPLOYMENT.md): bundle ID
   `app.waddify`, Team ID and key ID from section 4, and the `.p8` file in base64.
   Leave Google's line alone.
2. **Redeploy**, then run the check of Step 9.5. `apple` must answer `401
   social_token_invalid` instead of `503 social_disabled`.
3. **Fix the TestFlight build.** It last stopped with `xcodebuild
   -showBuildSettings timed out after 4 retries`. Untested fix: set
   `FASTLANE_XCODEBUILD_SETTINGS_TIMEOUT` (for example `120`) on the TestFlight
   step of `frontend/.github/workflows/store-testing.yml`.
4. **App.** In `quick-delivery-mobile` → Settings → Secrets and variables →
   Actions → Variables, set `GOOGLE_IOS_CLIENT_ID` to the iOS client ID of
   section 4 and `APPLE_SIGN_IN` to `true`. Only after step 2: the button shows
   in every iPhone build made from then on.
5. **Mail to Hide My Email addresses.** Register our sender domain with Apple
   (<https://developer.apple.com/help/account/capabilities/configure-private-email-relay-service/>),
   or these customers get no mail from us.
6. **Test** the TestFlight build on a real iPhone with the list in the
   [frontend guide](../../frontend/docs/SOCIAL_SIGN_IN.md), then update section 1.

To turn it off again: empty the four server variables and redeploy, and delete
`APPLE_SIGN_IN`. Accounts made with Apple can then only sign in after a password
reset by email, and an account erased meanwhile is not revoked at Apple.

Separately, before the store release: *Publish app* in Google Cloud, which needs
a home page and a privacy policy link.

## 8. Adding a provider

The account side is generic: `Identity`, tickets, linking, `social_identities`
and the two pages do not depend on the provider. Decide first:

- **What proves who the user is?** `POST /auth/social/login` takes an ID token
  made for our app. A provider that only gives an access token needs its own
  check on the server that the token was issued to **our** app. Accepting any
  valid token would let another app sign in as its users.
- **Does it give an email, and is it verified?** Without one the sign-in stops at
  `social_email_missing`. Never set `EmailVerified` because an address is
  merely present, and set `EmailOwned` only if the provider runs the mailbox:
  it links to an existing account without a code.
- **Does it need a client secret or have to be told about a deletion?** The secret
  stays on the server. Apple's exchange and revoke are the example.
- **iPhone:** App Review 4.8, so not without Apple's button.

Then change:

1. `internal/social/`: the constant, `issuer()`, `Verify`, a fake in
   `socialtest/`, tests.
2. `config.go`: its variables, off when empty, refused when malformed. Add them to
   the three compose files, both `.env` examples and Step 9.5.
3. `handlers/social.go` only if it needs an extra step, as Apple does.
4. `social_sign_in.dart`: the enum, `offered`, the sheet. The enum name is the
   server's `provider` value. Then the button and its logo.
5. `build-apk.yml`, `store-testing.yml` and `Fastfile`: the build variables.
6. This file, the frontend guide, and the store privacy forms.

A provider that signs in through the browser also needs its start and callback
routes exempted from the gateway's version gate
(`services/api-gateway/internal/middleware/version_gate.go`): a browser never
sends `X-App-Version`, so it gets `426` while a minimum version is enforced.

### Considered and not added (2026-12-26)

- **Facebook.** Signing in anyone without a role on the app needs Advanced Access,
  which requires Business Verification
  (<https://developers.facebook.com/documentation/development/graph-api/overview/access-levels>).
  The email can be missing and is not documented as verified.
- **X.** The API is prepaid; a user read is listed at $0.010
  (<https://docs.x.com/x-api/getting-started/pricing>).
