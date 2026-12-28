# Sign in with Google and Apple

Issue #12. On Android in the customer app and the Console, on iPhone in the customer app, never in Employees. The flow, the data, the current IDs and what is
left are in [docs/runbooks/SOCIAL-SIGN-IN.md](../../docs/runbooks/SOCIAL-SIGN-IN.md)
(repository `saas-core`), the server side in
[docs/DEPLOYMENT.md, Step 9.5](../../docs/DEPLOYMENT.md). Turn the server on
first: a button in front of a server that answers `503 social_disabled` only
shows an error.

## Turning it on

Repository **variables** of `quick-delivery-mobile` (they are IDs, not
secrets). While they are empty the buttons do not exist.

| Variable | Value | Used by |
|---|---|---|
| `GOOGLE_SERVER_CLIENT_ID` | the **Web application** client ID, the same as `GOOGLE_SIGN_IN_CLIENT_IDS` on the server | Android and iOS |
| `GOOGLE_IOS_CLIENT_ID` | the **iOS** client ID of `app.waddify` | iOS |
| `APPLE_SIGN_IN` | `true` | iOS |

On an iPhone Google shows only together with Apple (App Review 4.8). Android
offers Google only.

**Android.** Google recognises the app by package name and signing key, so for each
app with the button every key that signs a build needs its own Android client in the Google Cloud
project: the upload key (the APKs of `build-apk.yml`), Play's app-signing keys
(Play Console → App signing, different for each app, the current and the previous one), and the debug
key of a local build. The client ID itself is not used anywhere. If a key is missing, Google
closes its sheet as if the user had cancelled; `adb logcat` shows why.

**iOS.** Enable *Sign In with Apple* on the App ID `app.waddify`, then run
**Store testing (iOS signing setup)** once: the old provisioning profile is
void. Fastlane adds the entitlement (`ios/Runner/Runner-customer.entitlements`)
and Google's URL scheme only to a customer build with these variables, so other
builds sign as before.

**Google Cloud.** The app asks only for the name and email, so any Google account
can sign in while the consent screen is in *Testing*; the test user list is not
needed (<https://support.google.com/cloud/answer/15549945>). *Publish app* needs
a home page and a privacy policy link under Branding.

## On a phone from your computer

```bash
flutter run --flavor customer --dart-define=APP_CLIENT=customer \
  --dart-define=GOOGLE_SERVER_CLIENT_ID=<web client id>
```

An iPhone run from Xcode also needs `--dart-define=GOOGLE_IOS_CLIENT_ID=...`,
`--dart-define=APPLE_SIGN_IN=true`, the *Sign in with Apple* capability on the
Runner target, and `GOOGLE_IOS_URL_SCHEME` (the iOS client ID reversed) as a
build setting.

## Check on a real phone

Widget tests replace the Google and Apple sheets, so try these by hand:

1. New Google account: name filled in, phone asked, then home. Sign out and in
   again: straight home.
2. A Gmail address that already has a password account: straight home, and the
   password still works.
3. Another address that already has an account: one code, the first time only.
4. iPhone: Apple with **Hide My Email**, then check that a mail from us arrives.
5. An account made with Google: turn 2-step verification off, change the email,
   delete the account. Each asks for Google again.
6. Close the Google or Apple sheet: nothing happens, no error.
7. Console with a new Google account: an owner whose business waits for approval.
8. Console with the Google account of a customer: "This account is for another app".
9. Employees: no Google or Apple button, only email and password.
