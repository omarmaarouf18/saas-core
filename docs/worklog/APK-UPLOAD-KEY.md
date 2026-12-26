# Worklog: APK-UPLOAD-KEY — sign the release APKs with the upload key

## Task and scope
- Task ID: APK-UPLOAD-KEY (issues #12 and #60, item 1)
- Allowed paths: `frontend/.github/workflows/build-apk.yml`, the docs and comments that describe it
- Branch: claude/apk-upload-key, created from logic-exploitation

## Decisions taken
- `build-apk.yml` signs with the upload key that `store-testing.yml` already uses, from the same repository secrets, and fails without them. Three published releases (builds 81 to 83) carried three different debug certificates, so Google sign-in could not recognise the app and no release installed over the other.
- A phone that has an older APK uninstalls it once.

## Changes per commit (message only — NO SHAs)
1. `ci(mobile): sign the release APKs with the upload key (#60)`

## Verification
- `make check` — PASS
- The certificates of builds 81, 82 and 83 were read from the published APKs: three different SHA-1 values.

## Unverified
- A run of the workflow itself: it runs only in the mobile repository, after the sync.
- That the keystore in the secrets has the SHA-1 Play Console shows for the upload key. Check it on the first APK, because the Google client is registered for that value.

## Follow-ups / out-of-lane findings
- The secret `MAPS_API_KEY` is not set in the mobile repository, so every release workflow stops at its guard.

## Open questions
- none
