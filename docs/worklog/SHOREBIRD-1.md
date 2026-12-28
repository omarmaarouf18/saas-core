# Worklog: SHOREBIRD-1 — Updates without a store release

## Task and scope
- Task ID: SHOREBIRD-1
- Item IDs covered: none
- Allowed paths: `frontend/.github/workflows/**`, `frontend/fastlane/**`, `frontend/tool/**`, `frontend/docs/**`, `frontend/README.md`, `docs/README.md`, `scripts/test_shorebird_release.sh`, `frontend/test/core/app_version_test.dart` (pins the text of `build-apk.yml`)
- Agent branch: claude/project-thread-uwuonr, created from logic-exploitation

## Decisions taken
- Everything stays off until `frontend/shorebird.yaml` exists: it needs the owner's Shorebird account. With the file present and anything missing, the build stops instead of quietly making an app that cannot be patched.
- Flutter stays 3.44.9. Patches with images or fonts need a release built with 3.50.2 or newer; the upgrade means new goldens and was left out.
- `build-apk.yml` build numbers are now run number x 10: both channels had already made a `3.0.0+82`, and Shorebird allows each version once per platform.
- The APK build now passes the same dart-define names as the store build, because a patch must use the defines of its release.
- Split APKs stay plain Flutter builds: Shorebird does not support them.
- `PrivacyInfo.xcprivacy` is not changed yet: today's builds do not contain Shorebird. It changes together with `shorebird.yaml`.

## Changes per commit (message only — NO SHAs)
1. `feat(mobile): build releases Shorebird can patch, and publish patches (SHOREBIRD-1)`
2. `docs(mobile): Shorebird setup, keys, publishing and rollback (SHOREBIRD-1)`

## Verification
- `make check` (full gate) — PASS, with local MongoDB 7.0.14 and Redis
- Employees app, Android arm64 APK, built with Shorebird's Flutter 3.44.9 and made-up app IDs, nothing uploaded — built, with Shorebird's updater inside
- `bash scripts/test_shorebird_release.sh`, `test_maps_api_key_release.sh`, `test_apk_channel.sh` — PASS
- `ruby -c frontend/fastlane/Fastfile` — Syntax OK
- `actionlint` on the mobile workflows — only the custom runner label `xcode-27`, which was there before

## Unverified
- `shorebird release`, `patch` and `rollback` against the real service: needs the owner's account.
- Everything on iOS: needs macOS and the signing keys.
- The workflows on GitHub: they run in `quick-delivery-mobile` after a sync.
- The current production values of the version check.

## Follow-ups / out-of-lane findings
- The forced update (ADR-0018) has one `download_url` for all apps and platforms, and it is the customer APK. It needs one link per app and platform before the check is turned on.
- Flutter 3.50.2 or newer would let patches carry images and fonts.

## Open questions
- none
