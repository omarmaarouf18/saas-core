# Worklog: APP-CHECK-IOS: iPhone Firebase config for App Check

## Task and scope
- Task ID: APP-CHECK-IOS
- Item IDs covered: issue 28 (iPhone App Check config, keeping push off on iPhone)
- Allowed paths (lane from the task prompt): `frontend/ios/firebase_config.sh`, `frontend/ios/Runner.xcodeproj/project.pbxproj`, `frontend/.gitignore`, `frontend/tool/ios_firebase_config.sh`, `frontend/.github/workflows/store-testing.yml`, `frontend/.github/workflows/shorebird-patch.yml`, `frontend/lib/services/push_setup.dart`, `frontend/lib/services/push_notification_service.dart`, `frontend/lib/services/notification_tap_router.dart`, `frontend/lib/main.dart`, `frontend/ios/Runner/Info.plist`, `frontend/test/default_push_adapter_test.dart`, `frontend/test/services/push_notification_service_test.dart`, `scripts/test_ios_firebase_config.sh`, `frontend/docs/PUSH.md`, `docs/runbooks/APP-CHECK.md`, `docs/worklog/APP-CHECK-IOS.md`
- Agent branch: `claude/app-check-ios`, created from `claude/project-thread-yzmqzp`

## Decisions taken
- Push stays off on iPhone behind `--dart-define=IOS_PUSH=true` (`kIosPush` and `pushMessagingSupported`), while Firebase itself still starts so App Check can get DeviceCheck tokens.
- `FirebaseMessagingAutoInitEnabled` is set to `false` in `frontend/ios/Runner/Info.plist` so the native `firebase_messaging` plugin does not register for remote notifications or fetch a token when Firebase starts.

## Changes per commit (message only, no SHAs)
1. `feat: Firebase config in the iPhone builds, push stays off there (#28)`

## Verification
- `make check`: see the final report of the task
- App Check page, 2026-12-30: the three iOS apps show Registered with DeviceCheck, Key ID and Team ID as in the runbook.
- `flutter analyze`: no issues. `flutter test`: all 1755 tests pass.
- `scripts/test_ios_firebase_config.sh`, `test_shorebird_release.sh`, `test_ios_location_usage.sh`: pass. Seven deliberate faults in the scripts, the Xcode project, a workflow and Info.plist were each caught by the first one.
- `shellcheck` on the three new scripts and `go test ./docgen/...` in `shared/infra`: pass. `actionlint` on both workflows: only the unknown runner label `xcode-27`, as before.
- `project.pbxproj` read with a small parser: one new object, one changed (the Runner build phases), no missing reference.

## Unverified
- No iOS build, no Xcode run of the new "Firebase config" phase, no real iPhone, and no real DeviceCheck token (needs macOS and a phone).
- No test covers `FirebasePushTapSource` with Firebase started on iOS.
- The real `plutil` and macOS `base64` were not used; the tests use a stand-in for `plutil`.
- Whether Shorebird accepts a patch whose build has the config when its release had none.

## Follow-ups / out-of-lane findings
- `frontend/docs/STORE_TESTING.md` needs the three secrets (`GOOGLE_SERVICE_INFO_CUSTOMER_B64`, `GOOGLE_SERVICE_INFO_CONSOLE_B64`, `GOOGLE_SERVICE_INFO_EMPLOYEES_B64`) added; it is open in another pull request, so it was not edited here.

## Open questions
- none
