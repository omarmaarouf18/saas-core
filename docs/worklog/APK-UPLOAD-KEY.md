# Worklog: APK-UPLOAD-KEY — sign the release APKs with the upload key

## Task and scope
- Task ID: APK-UPLOAD-KEY (issues #12 and #60, item 1)
- Allowed paths: `frontend/.github/workflows/build-apk.yml`, `store-testing.yml`, `fastlane/Fastfile`, their script test, and the docs and comments that describe them
- Branch: claude/apk-upload-key, created from logic-exploitation

## Decisions taken
- `build-apk.yml` signs with the upload key that `store-testing.yml` already uses, from the same repository secrets, and fails without them. Three published releases (builds 81 to 83) carried three different debug certificates, so Google sign-in could not recognise the app and no release installed over the other.
- A phone that has an older APK uninstalls it once.

- The maps guard stays closed by default. The repository variable `ALLOW_BUILD_WITHOUT_MAPS=true` opens it with a warning. The owner chose a test release without the map until a Maps key exists.

## Changes per commit (message only — NO SHAs)
1. `ci(mobile): sign the release APKs with the upload key (#60)`
2. `ci(mobile): allow a test release without the map key`

## Verification
- `make check` — PASS
- The certificates of builds 81, 82 and 83 were read from the published APKs: three different SHA-1 values.

## Unverified
- A run of the workflow itself: it runs only in the mobile repository, after the sync.
- That the keystore in the secrets has the SHA-1 Play Console shows for the upload key. Check it on the first APK, because the Google client is registered for that value.

## Follow-ups / out-of-lane findings
- The secret `MAPS_API_KEY` is not set in the mobile repository, so the released apps show "Map unavailable". Set it and delete `ALLOW_BUILD_WITHOUT_MAPS`.

## Open questions
- none
