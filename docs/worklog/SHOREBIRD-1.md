# Worklog: SHOREBIRD-1 — Updates without a store release

## Task and scope
- Task ID: SHOREBIRD-1
- Item IDs covered: none
- Allowed paths: `frontend/.github/workflows/**`, `frontend/fastlane/**`, `frontend/tool/**`, `frontend/docs/**`, `frontend/README.md`, `docs/README.md`, `frontend/shorebird.yaml`, `frontend/pubspec.yaml` (asset line only), `frontend/ios/Runner/PrivacyInfo.xcprivacy`, `frontend/ios/Podfile`, `frontend/android/app/src/main/AndroidManifest.xml` (INTERNET), `scripts/test_shorebird_release.sh`, `frontend/test/core/app_version_test.dart` (pins the text of `build-apk.yml`)
- Agent branch: claude/project-thread-uwuonr, created from logic-exploitation

## Decisions taken
- `frontend/shorebird.yaml` turns it on; the owner made the account and the GitHub secret, and `shorebird init` ran once on a copy of the project. With the file present and anything missing, the build stops instead of quietly making an app that cannot be patched.
- Flutter stays 3.44.9. Patches with images or fonts need a release built with 3.50.2 or newer; the upgrade means new goldens and was left out.
- `build-apk.yml` build numbers are now run number x 10: both channels had already made a `3.0.0+82`, and Shorebird allows each version once per platform.
- The APK build now passes the same dart-define names as the store build, because a patch must use the defines of its release.
- Split APKs stay plain Flutter builds: Shorebird does not support them.
- `PrivacyInfo.xcprivacy` lists what Shorebird collects. The matching answers in App Store Connect and Play Console are owner steps.
- The macOS entitlements that `shorebird init` writes were not kept: no macOS app is shipped. Its INTERNET line was first left out too, which was wrong: see below.
- The first release with Shorebird on failed in all three app builds, and nothing was published. (1) `shorebird` announces its shell completion on stdout the first time, which breaks its own `flutter` command: the workflows now run it once first. (2) `shorebird release android` wants INTERNET in the main manifest: added. (3) Not Shorebird: Xcode 27 fails on pods with a deployment target below iOS 15, where Xcode 26 only warned: `ios/Podfile` is now committed and raises them.

## Changes per commit (message only — NO SHAs)
1. `feat(mobile): build releases Shorebird can patch, and publish patches (SHOREBIRD-1)`
2. `docs(mobile): Shorebird setup, keys, publishing and rollback (SHOREBIRD-1)`
3. `feat(mobile): turn Shorebird on for the three apps (SHOREBIRD-1)`
4. `fix(mobile): make the Shorebird and Xcode 27 builds pass (SHOREBIRD-1)`

## Verification
- `make check` (full gate) — PASS, with local MongoDB 7.0.14 and Redis
- Employees app, Android arm64 APK, built with Shorebird's Flutter 3.44.9 and made-up app IDs, nothing uploaded — built, with Shorebird's updater inside
- `bash scripts/test_shorebird_release.sh`, `test_maps_api_key_release.sh`, `test_apk_channel.sh` — PASS
- `ruby -c frontend/fastlane/Fastfile` — Syntax OK
- The completion failure was reproduced with a new home folder, and is gone after the first run.
- `pod install` on Linux with Flutter's own Podfile gives the targets of the failed run (9.0, 13.0 and two of 14.0); with ours every target is 15.0.
- `actionlint` on the mobile workflows — only the custom runner label `xcode-27`, which was there before

- On GitHub: releases of the three apps (APK `3.0.0+870`, Play and TestFlight `3.0.0+101`).
- 2026-12-29, Employees `3.0.0+870`, Android: patch 1 (one extra line on the login page) published to stable from a branch on the released commit, and rolled back. The owner saw the line appear and then disappear on a phone.
- 2026-12-29, Employees `3.0.0+101`, iOS: patch built on GitHub as a dry run, nothing uploaded.

## Unverified
- A patch on an iPhone, and on an app installed from Google Play.
- The current production values of the version check.

## Follow-ups / out-of-lane findings
- The forced update (ADR-0018) has one `download_url` for all apps and platforms, and it is the customer APK. It needs one link per app and platform before the check is turned on.
- Flutter 3.50.2 or newer would let patches carry images and fonts.

## Open questions
- none
