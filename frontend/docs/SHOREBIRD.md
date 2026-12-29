# Updating installed apps without a store release (Shorebird)

SHOREBIRD-1. [Shorebird](https://docs.shorebird.dev) replaces the Dart code of an
app that is already on the phone. A bug in a screen, a text or an animation can
be fixed in minutes instead of waiting for a store release.

**State: on.** The account, the three apps and the GitHub key exist since 2026-12-28.
A patch and its rollback were tried on 2026-12-29 on a real Android phone (Employees,
`3.0.0+870`, patch 1): both worked. On an iPhone, only the build of a patch was tried.
From the first build on `main` of `quick-delivery-mobile` that has `shorebird.yaml`, each
build is also uploaded to Shorebird and can be patched. To turn it off, remove
`shorebird.yaml` and its line in `pubspec.yaml`: builds are then plain Flutter builds.

- **Only builds made after the setup can be patched.** A phone with an older
  version has to update from the store (or the APK link) once first.
- A phone downloads a patch in the background when the app starts, and runs it
  **the next time the app is opened from scratch**. It needs no tap and shows no
  message.

| Change | Patch | Store release |
|---|---|---|
| Dart code: screens, logic, translations, animations written in code | yes | |
| Images, fonts and other files in `assets/` | | yes, while Flutter is older than 3.50.2 (we use 3.44.9) |
| A plugin with native code, anything in `android/` or `ios/`, permissions | | yes |
| App icon, splash screen, app name, version number | | yes |
| Flutter version | | yes |

Both stores allow this as long as a patch does not change what the app is for
([Shorebird's answer, with the store rules](https://docs.shorebird.dev/code-push/faq/)).

---

## 1. Files

| File | What it does |
|---|---|
| `shorebird.yaml` | the Shorebird app ID of each app and the Flutter version. No secrets. Written by `shorebird init` (section 2) |
| `tool/shorebird_mode.sh` | decides whether a build uses Shorebird. With `shorebird.yaml` present and anything missing, it stops the build |
| `.github/workflows/build-apk.yml` | the universal APKs become Shorebird releases. The per-ABI APKs stay plain builds and never get patches |
| `.github/workflows/store-testing.yml` | the Play and TestFlight builds become Shorebird releases |
| `.github/workflows/shorebird-patch.yml` | manual: publish, promote, rollout, rollback |
| `fastlane/Fastfile` | `android internal`, `ios internal` (release) and `android patch`, `ios patch` |
| `scripts/test_shorebird_release.sh` (saas-core) | checks the wiring; part of `make check` and CI |

---

## 2. First-time setup (once)

> Steps 1 to 4 were done on 2026-12-28. **Step 5 is still open.** The steps stay here in case
> the account has to be set up again.

The account and its terms belong to the owner. Nobody else can do steps 1 and 3.

1. Create an account on [console.shorebird.dev](https://console.shorebird.dev). The free plan is
   enough to start (section 6).
2. Create the three apps. On a computer with this repo and Flutter:
   ```bash
   curl -fsSL https://shorebird.dev/install.sh | bash   # installs to ~/.shorebird
   shorebird login                                      # opens the browser
   cd frontend
   shorebird init --display-name "Waddify"
   ```
   It finds the flavors `customer`, `console` and `employees`, creates an app for
   each, writes `shorebird.yaml` and adds it to the assets in `pubspec.yaml`. Then add
   this line at the end of `shorebird.yaml`:
   ```yaml
   flutter_version: 3.44.9
   ```
   `init` needs `android/gradlew`, which is not in git: build the Android app once first.
   It also adds the INTERNET permission to the main `AndroidManifest.xml`. Keep it: without
   it `shorebird release android` refuses to build. Its edit of the macOS entitlements is not
   needed, we ship no macOS app.
3. Create the key for GitHub: Shorebird console → organization **Settings** →
   **Service accounts** → **Create service account**, name `GitHub Actions`, role
   **Developer** → **Create key** (it expires after a year unless you choose otherwise).
   It is shown once. Paste it straight into
   [the secrets of `quick-delivery-mobile`](https://github.com/omarmaarouf18/quick-delivery-mobile/settings/secrets/actions)
   as `SHOREBIRD_TOKEN`. Never send it in a chat or commit it.
4. Run `bash scripts/test_shorebird_release.sh`, then commit `shorebird.yaml` and
   `pubspec.yaml`. Do step 3 **before** this reaches `main`: with the file and
   without the key, the builds stop.
5. Update the store privacy answers (section 7).

> Never run `shorebird init --force`. It makes new apps, and phones that already
> have the app would never get a patch again. Any later `shorebird init` rewrites
> the file and drops `flutter_version`; the check in step 4 catches that.

---

## 3. Keys

| Key | What it does | Where it is kept | How to replace it |
|---|---|---|---|
| `SHOREBIRD_TOKEN` | lets GitHub upload releases, publish patches and roll them back. **Whoever has it can change the code of the apps on the phones** | secret in `quick-delivery-mobile` (not in saas-core). It cannot be read back, from GitHub or from Shorebird | make a new key as in setup step 3, overwrite the secret, then **Revoke** the old key in the console |
| Shorebird login | the account: plan, apps, service accounts, all patches | with the owner only | Shorebird console |
| App IDs | tell the app which patches are its own. Not secret | `frontend/shorebird.yaml` | never change them (see the warning above) |
| Patch signing key | a phone refuses a patch that is not signed with it | with Shorebird, which signs every patch. There is nothing for us to store or lose | console → organization settings → Patch signing, then a new store release |

A patch build also uses the keys the release was built with: the upload keystore,
the Maps key, the Firebase file, and for iOS the App Store Connect and match keys.
They are listed in [STORE_TESTING.md](STORE_TESTING.md#23-secrets-and-variables-repo-quick-delivery-mobile).

- **The key leaked:** revoke it in the console first, which stops it at once. Look at the
  patches of each app for one nobody made and roll it back. Then make a new key.
- **The key expired:** builds and patches fail when they sign in to Shorebird. Make a new
  key. Note the expiry date when you create it. The apps on the phones do not use this
  key and keep working.

---

## 4. Publishing

### A release (store or APK)

Nothing changes: a push to `main` builds all three apps as before, and the run
summary says `Shorebird patches: on`. Note the version with its build number, such
as `3.0.0+91`. Patches are made for that exact version.

| Channel | Build number | Example |
|---|---|---|
| Website / GitHub APK | workflow run × 10 | `3.0.0+860` |
| Play and TestFlight | workflow run × 10 + attempt (1 to 9) | `3.0.0+91` |

The APKs are for phones only (no x86_64), and patches follow the release by themselves.

Every channel and every version needs its own patch. If phones run both versions
above, publish the patch twice.

### A patch

Everything is in GitHub → `quick-delivery-mobile` → Actions →
[**Shorebird patch**](https://github.com/omarmaarouf18/quick-delivery-mobile/actions/workflows/shorebird-patch.yml)
→ Run workflow.

1. **Get the right code.** The patch must be the released code plus the fix. If `main`
   moved on, make a branch from the released commit, put the fix on it and choose that
   branch in *Use workflow from*. The commit is the one of the build run; for the APK it is
   also the tag `app-release-<sha>`. The same fix must also go into saas-core, or the
   next release brings the bug back.
2. **Publish to testers.** `action: publish`, the `release_version`, `track: staging`.
   `dry_run` builds and checks without uploading. The log shows the patch number.
3. **Try it on an Android phone** connected to a computer that is signed in to Shorebird:
   ```bash
   cd frontend
   shorebird preview --flavor customer --release-version 3.0.0+91 --track staging
   ```
   It removes the installed app and its data from that phone. Open the app, close it
   fully and open it again: the second start runs the patch. An iPhone cannot do this,
   because our iOS builds are signed for the App Store: try the patch on a version that
   only TestFlight testers have, or start with a small percentage.
4. **Give it to some users.** `action: promote`, the `patch_number`, `percent: 10`.
5. **Give it to everybody.** `action: rollout`, `percent: 100`. A percentage only goes up.

A build that stops with *native changes* or *asset changes* is right: that change
needs a store release. Do not work around it.

---

**When a release build fails part way,** do not use *Re-run jobs* on `build-apk.yml`: it keeps
the build number, and Shorebird refuses a version it already has. Start a new run with
*Run workflow*. For `store-testing.yml`, *Re-run all jobs* makes a new number; *Re-run failed
jobs* does not.

## 5. Going back

- **Roll back:** the same workflow, `action: rollback`, the `release_version` and the
  `patch_number`. Or, faster: Shorebird console → the app → the release → **⋮** on the
  patch → **Roll back**.
- A phone learns about it the next time the app starts, and runs the previous code the
  time after that. It gets the previous patch, or the store version if there was none.
- A rolled-back patch can be turned on again from the console (**Roll forward**).
- A patch that cannot load at all is dropped by the phone itself.
- If the app crashes before it can ask Shorebird, a rollback cannot reach it. That is
  why a patch goes to staging and then to a small percentage first.
- Data the patch saved on the phone stays there. Do not change the format of saved
  data in a patch.

---

## 6. Limits

- **Free plan (read 2026-12-28):** 5,000 patch installs a month over all apps, 5 apps,
  only the owner's account. One phone taking one patch is one install, so a patch to
  1,000 phones uses 1,000. At the limit phones get no more patches **and no rollbacks**
  until the next month or a bigger plan ([prices](https://shorebird.dev/pricing)).
- **Flutter version:** the version in `shorebird.yaml` must be the one in saas-core CI.
  The check in `scripts/` fails when they differ. A patch always uses the version of its
  release. From 3.50.2 patches can also carry `assets/`.
- **Never build iOS with `--obfuscate` or `--split-debug-info`** on Flutter 3.44.9: a patch
  can then crash the app at launch
  ([known problem](https://docs.shorebird.dev/getting-started/flutter-version/)).
- **iOS patches run changed code slower** than the original, usually too little to notice.
- **`Podfile.lock` is not committed**, so a newer CocoaPods or pod between the release and
  the patch can make Shorebird refuse an iOS patch.
- The version the app sends to the server (`X-App-Version`) does not change with a patch.

---

## 7. Store privacy answers

Shorebird sends a random install number, and an error text when a patch fails. Neither
is tied to the user. Add them when the first Shorebird build goes to a store
([details](https://docs.shorebird.dev/system/store-privacy-declarations/)):

- **App Store Connect, App Privacy** (three apps): *Device ID* and *Crash Data*, both not
  linked, not used for tracking, for App Functionality and Analytics. `ios/Runner/PrivacyInfo.xcprivacy`
  already lists both.
- **Play Console, Data safety** (three apps): *Device or other IDs* and *Crash logs*,
  collected, not shared, required, for App functionality and Analytics.

---

## 8. When a patch is not enough: forced update

For a change a patch cannot carry, the server can refuse old versions (ADR-0018). In the
ops console (`kyc-reviewer-console`), **App versions** sets the lowest version allowed and turns the check on. An
older app then shows only the "update the app" page. This works today, with one gap: there
is one download link for all apps, and it is the customer APK. An iPhone, a Play install,
Waddify Console and Waddify Employees need their own links before the check is turned on.
