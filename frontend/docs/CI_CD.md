# CI/CD Pipeline & Hot-Swap Sync Architecture

This document describes the automated synchronization and build pipeline linking the primary development repository ([omarmaarouf18/saas-core](https://github.com/omarmaarouf18/saas-core)) to the standalone mobile frontend repository ([omarmaarouf18/quick-delivery-mobile](https://github.com/omarmaarouf18/quick-delivery-mobile)).

---

## 1. Architecture Overview (Hot-Swap Sync Model)

To avoid manual copy-pasting between repositories while maintaining a clean, standalone repository for Flutter mobile development, the platform uses an automated two-stage pipeline:

```
[saas-core] (frontend/ directory)
     │
     │  Push to `main` touching `frontend/**`
     ▼
[.github/workflows/sync-mobile-frontend.yml] (in saas-core)
     │  1. `git subtree split --prefix=frontend`
     │  2. `git push ... quick-delivery-mobile main --force`
     ▼
[quick-delivery-mobile] (main branch updated)
     │
     │  Push to `main`
     ▼
[.github/workflows/build-apk.yml] (in quick-delivery-mobile)
     │  1. `subosito/flutter-action` (Flutter 3.44.9, pinned)
     │  2. For customer, console and employees: `flutter build apk --release`
     │     (universal) and `--split-per-abi`, with `--flavor`, APP_CLIENT,
     │     `--build-number=<run number x 10>`, API_BASE_URL and APP_VERSION
     │  3. `actions/upload-artifact@v4` + GitHub release + app-release.json
     ▼
[Artifact app-release-<sha>: waddify.apk, waddify-console.apk,
 waddify-employees.apk (universal), the same with -<abi>, and app-release.apk]
```

The same push also starts `store-testing.yml` (Google Play and TestFlight testing): see [STORE_TESTING.md](STORE_TESTING.md).

---

## 2. Stage 1: Auto-Sync Pipeline (`saas-core` -> `quick-delivery-mobile`)

* **Source Workflow**: `.github/workflows/sync-mobile-frontend.yml` in `omarmaarouf18/saas-core`.
* **Triggers**:
  - `push` events to `main` only.
  - Manual trigger: `workflow_dispatch`.
  - Path-scoped filter: `paths: ["frontend/**"]` (only runs when files under `frontend/` change).

### Mechanics
1. **Subtree Extraction**: The workflow runs `git subtree split --prefix=frontend` to isolate commit history for the `frontend/` directory, rewriting commit paths so `frontend/` contents sit at the root of the resulting commit tree.
2. **Force-Push Mirror**: The isolated commit tree is force-pushed to the `main` branch of `omarmaarouf18/quick-delivery-mobile` with a short-lived GitHub App token (`APP_ID` and `APP_PRIVATE_KEY`).
3. **Failure Isolation**: If either subtree extraction or git push fails, the workflow fails loudly with a non-zero exit code and clear diagnostic log entries.

> [!WARNING]
> Because `quick-delivery-mobile` is a downstream push mirror, any commits pushed directly to `quick-delivery-mobile`'s `main` branch will be overwritten during the next sync. All mobile app changes must originate in `saas-core`.

---

## 3. Stage 2: Auto-Build Pipeline (`quick-delivery-mobile`)

* **Target Workflow**: `.github/workflows/build-apk.yml` in `omarmaarouf18/quick-delivery-mobile`.
* **Triggers**:
  - `push` events to `main` (triggered automatically whenever Stage 1 lands a sync commit).
  - `workflow_dispatch` (manual trigger via GitHub Actions UI).

### Execution Steps
1. **Environment Setup**:
   - Checkout code via `actions/checkout@v4`.
   - Set up Java JDK 17 (Temurin distribution) via `actions/setup-java@v4`.
   - Set up Flutter **3.44.9** via `subosito/flutter-action@v2` (`flutter-version: '3.44.9'`, the same pin as saas-core CI in `.github/workflows/ci.yml`; bump both together, and regenerate goldens in the same change).
2. **Dependency Resolution & Secrets**:
   - Executes `flutter pub get`.
   - **Maps key (`MAPS_API_KEY`, required)**: fails closed before building (`Require Maps API key`) if the repository secret `MAPS_API_KEY` is missing or empty, unless the variable `ALLOW_BUILD_WITHOUT_MAPS` is `true` (`build-apk.yml` exports `MAPS_API_KEY` in the build step `env:` for Gradle and passes `--dart-define=MAPS_API_KEY="${MAPS_API_KEY}"` across all three flavors). See [STORE_TESTING.md](STORE_TESTING.md#23-secrets-and-variables-repo-quick-delivery-mobile) for restrictions and wiring.
   - **Signing key (required)**: `Require the signing key` stops the run when `ANDROID_UPLOAD_KEYSTORE_B64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS` or `ANDROID_KEY_PASSWORD` is missing. Every APK is signed with the upload key, so a new version installs over the old one.
   - **Firebase config (push)**: decodes the repository secret `GOOGLE_SERVICES_JSON_B64` into `android/app/google-services.json` (never committed) and checks it matches the Waddify application IDs. Without the secret the build still succeeds with push disabled, and the run summary says "push disabled in this build". See [PUSH.md](PUSH.md).
3. **Version** (ADR-0018):
   - `version` = the semver part of `pubspec.yaml` `version:`; `build_number` = `github.run_number` × 10 (store builds use the numbers between, see [SHOREBIRD.md](SHOREBIRD.md#4-publishing)); `full_version` = `<version>+<build_number>` (e.g. `3.0.0+570`).
   - `full_version` is compiled in with `--dart-define=APP_VERSION=...` and sent by the app as `X-App-Version` (`lib/core/app_version.dart`). The api-gateway gate strips the `+build` part, so only the semver is compared with `minimum_supported_version`.
4. **Release Compilation**, once per app (`--flavor X --dart-define=APP_CLIENT=X` for `customer`, `console`, `employees`), each with `--build-number=<build_number>`, `API_BASE_URL`, `APP_VERSION`, `MAPS_API_KEY` and `GOOGLE_SERVER_CLIENT_ID`. The files go to `dist/`:
   - `flutter build apk --release`: the **universal** APK (armeabi-v7a and arm64-v8a, which is every phone): `waddify.apk`, `waddify-console.apk`, `waddify-employees.apk`. `app-release.apk` is a copy of `waddify.apk`.
   - With `shorebird.yaml` in the repo the universal APK is built by `shorebird release android` instead, so it can be patched without a new release; split APKs never can. See [SHOREBIRD.md](SHOREBIRD.md).
   - `flutter build apk --release --split-per-abi`: one APK per ABI, `<app>-armeabi-v7a.apk` and `<app>-arm64-v8a.apk` (most phones).
   - All of them with `--target-platform android-arm,android-arm64`: x86_64 is only for emulators and some Chromebooks, and was a third of the universal APK. The Google Play bundle keeps it, because Play sends each phone only its own ABI. For an emulator, build locally.
   - `API_BASE_URL` defaults to `https://api.logiclinkeg.tech/api/v1` if the repository variable `vars.API_BASE_URL` is not set.
   - **Version-code rule**: the universal APK's Android version code is the build number `n`; Flutter gives each split APK an ABI offset (armeabi-v7a `1000 + n`, arm64-v8a `2000 + n`). Android refuses to install a lower version code over a higher one ("App not installed"), so a phone that installed a split cannot take the universal APK of any earlier, current or (until `n` passes the offset) later run.
   - **One channel**: the default download (`apk_url` on the website) and the in-app update are always a **universal** APK. In a forced update the gateway gives each app the link of its own file (`waddify.apk`, `waddify-console.apk`, `waddify-employees.apk`) from `X-App-Client`; an app from before the split goes to the latest release page. Split APKs are for manual install only, and a phone that installed a split must keep installing splits of the same ABI. Guarded twice: the workflow's jq check refuses to publish an `app-release.json` whose `apk_url` is not the universal file, and saas-core `scripts/test_apk_channel.sh` (run by `make check`) checks `build-apk.yml` and the links in the gateway.
5. **Artifact Upload**: `actions/upload-artifact@v4` attaches every APK in `dist/` as artifact `app-release-<short_sha>`.
6. **GitHub Release**: tag `app-release-<short_sha>` on `omarmaarouf18/quick-delivery-mobile` with all the APKs and install instructions in Arabic and English. `app-release.apk` keeps the pre-2.0 single-APK name, so `releases/latest/download/app-release.apk` always gives the customer app for any phone.
7. **Website** (`omarmaarouf18/logiclink`, GitHub App token): writes `app-release.json`:
   ```json
   {
     "version": "3.0.0",
     "full_version": "3.0.0+570",
     "build_number": "570",
     "build_sha": "<short_sha>",
     "apk_url": "https://github.com/omarmaarouf18/quick-delivery-mobile/releases/download/app-release-<sha>/app-release.apk",
     "apk_urls": {
       "armeabi-v7a": ".../waddify-armeabi-v7a.apk",
       "arm64-v8a": ".../waddify-arm64-v8a.apk",
       "universal": ".../app-release.apk"
     },
     "apps": {
       "customer": {
         "name": "Waddify",
         "application_id": "app.waddify",
         "apk_url": ".../waddify.apk",
         "apk_urls": {"arm64-v8a": ".../waddify-arm64-v8a.apk", "...": "..."}
       },
       "console": "same fields",
       "employees": "same fields"
     },
     "build_date": "<UTC ISO date>",
     "size_mb": "<universal APK size>"
   }
   ```
   `apk_url` is the universal `app-release.apk`, the same file as `apk_urls.universal` and `waddify.apk` (see the version-code rule in step 4); the per-ABI `apk_urls` are optional smaller downloads for manual install. Use `apps` for the download links of each app.
8. **Job Summary**: version, artifact name, short commit SHA, target API Base URL, and the one-channel note for the website team.

---

## 4. Downloading Build Artifacts

1. Navigate to [omarmaarouf18/quick-delivery-mobile/actions](https://github.com/omarmaarouf18/quick-delivery-mobile/actions), or the **Releases** page.
2. Select the latest **Build Release APKs** workflow run.
3. Scroll down to the **Artifacts** section and download `app-release-<sha>`.
4. Install the universal APK of the app you want (`waddify.apk`, `waddify-console.apk`, `waddify-employees.apk`): these are what the in-app update hands out, so later updates install over them. Install a split (`-arm64-v8a` on a current phone, `-armeabi-v7a` on an old 32-bit phone) only on a phone that will keep getting split APKs of the same ABI by hand; it cannot take the universal update.

---

## 5. Manually Re-Triggering Builds & Syncs

* **Manually Re-Build APK**:
  Navigate to **Actions** -> **Build Release APKs** -> click **Run workflow** -> select branch `main`.
* **Manually Sync Frontend**:
  Trigger a manual dispatch via `workflow_dispatch` (e.g. `gh workflow run sync-mobile-frontend.yml --ref logic-exploitation`) to manually sync from any feature branch for testing purposes, or push a commit to `main` touching any file in `frontend/` in `saas-core` for automatic production release sync.

---

## 6. Troubleshooting

Both stages fail fast (typically under 20 seconds) and print an explicit
`Error: ...` line rather than a stack trace, which makes the runs easy to
misread as "still starting" when they have actually already failed. Always
check the **last step** of the failed job first (`Push to quick-delivery-mobile`
for Stage 1, `Build Release APKs (3 apps, universal + one per ABI)` for Stage 2) before assuming a deeper issue.

### Stage 1 (`sync-mobile-frontend.yml`) failures

The workflow pushes with a short-lived token of the GitHub App `quick-delivery-automation`. The personal access token it used before (`MOBILE_REPO_PAT`) is revoked.

| Log line | Cause | Fix |
|---|---|---|
| The step *Generate GitHub App token* fails | `APP_ID` or `APP_PRIVATE_KEY` is missing or wrong in `saas-core` → Settings → Secrets and variables → Actions, or the App is not installed on `quick-delivery-mobile`. | Fix the two **Repository secrets** (not **Variables**), or add the repository to the App's installation. |
| `Error: APP_TOKEN is missing or empty.` | The token step gave no token. | Same as above. |
| `remote: Permission to ... denied` / `403` | The App has no write access to the repository's contents or workflow files. | Give the App `Contents` and `Workflows` read and write, and accept the new permissions on the installation. |
| `Error: git subtree split produced an empty commit SHA.` | No commits touching `frontend/**` exist on the branch being split, or the checkout is too shallow. | Keep `fetch-depth: 0` on the checkout, and check that the push changed files under `frontend/`. |
| `remote: Permission ... denied to github-actions[bot]` | The checkout kept the job's own `GITHUB_TOKEN` as a git credential for all of `github.com`, and it overrides the token in the push URL. | Keep `persist-credentials: false` on the *Checkout Repository* step. |

### Stage 2 (`build-apk.yml`) failures

| Symptom | Cause | Fix |
|---|---|---|
| Workflow never starts on `quick-delivery-mobile` after a successful sync | `push` trigger only fires on `main`; confirm Stage 1 actually force-pushed to `main` and not a differently-named branch. | Check `quick-delivery-mobile`'s default branch is `main`, and re-run Stage 1 if it pushed elsewhere. |
| `MAPS_API_KEY secret is not set; release builds would show "Map unavailable"` | The `MAPS_API_KEY` secret is missing or empty in `quick-delivery-mobile`. | Add the restricted Google Maps SDK key as `MAPS_API_KEY` under Repository secrets (see [STORE_TESTING.md](STORE_TESTING.md#23-secrets-and-variables-repo-quick-delivery-mobile)) and re-run via `workflow_dispatch`. |
| `signing secrets not set: ...` | One of the four `ANDROID_*` signing secrets is missing in `quick-delivery-mobile`. | Add them ([STORE_TESTING.md](STORE_TESTING.md#23-secrets-and-variables-repo-quick-delivery-mobile)) and re-run. |
| Build fails during `flutter build apk --release` with a network/dependency error | Transient Flutter/pub.dev outage, or a version mismatch introduced in `pubspec.yaml`. | Re-run the job (Actions -> failed run -> **Re-run failed jobs**); if it persists, reproduce locally with `flutter clean && flutter pub get && flutter build apk --release --flavor customer --dart-define=APP_CLIENT=customer`. |
| App installs but can't reach the backend | `API_BASE_URL` (repo variable) isn't set, so the workflow silently falls back to the default `https://api.logiclinkeg.tech/api/v1` baked into `build-apk.yml`. This is only correct if that domain is actually pointed at the production server and Caddy has a valid certificate for it. | Set the `API_BASE_URL` repository variable in `quick-delivery-mobile` -> Settings -> Secrets and variables -> Actions -> Variables if a different backend target is needed, or confirm the default domain is live per `docs/DEPLOYMENT.md`. |

### Frontend build (Android compileSdk) failures

| Symptom | Cause | Fix |
|---|---|---|
| `Execution failed for task ':file_picker:checkReleaseAarMetadata'` / `:file_picker is currently compiled against android-34` | A Flutter plugin (e.g. `flutter_plugin_android_lifecycle`) requires `compileSdk 36+`, but another plugin (`file_picker`) in the dependency tree is compiled against an older API level. Naively bumping `file_picker` to a version that supports SDK 36 (e.g. `^11.0.2`) can trigger a *separate* pub version-solving conflict, because newer `file_picker` releases depend on `web: ^1.1.0`, which is incompatible with `web_socket_channel: ^2.4.5` and `firebase_messaging`'s transitive `web: ^0.5.x` constraint. | Keep `file_picker` pinned at `^8.0.7` (the last version pub resolves cleanly against the rest of the dependency tree) and instead force every Android Gradle subproject — including plugin modules — to compile against SDK 36 directly in `frontend/android/build.gradle.kts`:<br>`subprojects { afterEvaluate { extensions.findByType<com.android.build.gradle.BaseExtension>()?.let { it.compileSdkVersion(36) } } }`<br>This resolves the AAR metadata mismatch without touching the dependency tree at all. |

### General diagnostic steps
1. Open the failed run directly (`Actions` tab on the relevant repo) and read the last expanded step first — the failure message is almost always explicit, not buried in a stack trace.
2. If reading logs isn't convenient in-browser, download the log archive from the run page (`⚙ menu -> Download log archive`) and inspect the numbered step file matching the red ❌ step.
3. Re-run only after fixing the underlying secret/permission/repo issue — re-running without a fix reproduces the same failure.
