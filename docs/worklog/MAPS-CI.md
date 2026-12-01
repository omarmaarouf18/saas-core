# Worklog: MAPS-CI — pass MAPS_API_KEY to every mobile release build

## Task and scope
- Task ID: `MAPS-CI` (parallel to `MAPS-QA`)
- Item IDs covered: Items 1–5 (complete)
- Allowed paths (lane from the task prompt):
  - Hot path granted: `frontend/.github/workflows/build-apk.yml`, `frontend/.github/workflows/store-testing.yml`
  - `frontend/fastlane/Fastfile`
  - `frontend/docs/STORE_TESTING.md`, `frontend/docs/CI_CD.md`
  - `scripts/test_maps_api_key_release.sh` (automatically run by `scripts/run_script_tests.sh`)
  - `docs/worklog/MAPS-CI.md`
  - Out of lane untouched: root `.github/**` (`sync-mobile-frontend.yml`), `frontend/lib/**`, `frontend/android/**`, `frontend/ios/**`, `frontend/pubspec.*`, `Makefile`, backend, and `MAPS-QA` docs (`frontend/docs/MAPS_DEVICE_CHECK.md`, `frontend/docs/MAPS_LOCAL_DEV.md`).
- Agent branch: `agent/MAPS-CI-maps-key-release`, created from `logic-exploitation` (`2a5b7444`)

## Environment check
```text
/home/omarmaarouf/Projects/saas-core-wt/MAPS-CI
## agent/MAPS-CI-maps-key-release
```

## Decisions taken
- Placed the fail-closed `Require Maps API key` guard step right after `Checkout Code` in `frontend/.github/workflows/build-apk.yml`, and right after `Check Play secrets` / `Check App Store secrets` (`if: steps.cfg.outputs.ready == 'true'`) in `frontend/.github/workflows/store-testing.yml` so unready store platforms continue skipping per `store-testing.yml` design while every release APK build and every ready store build fails closed with `MAPS_API_KEY secret is not set; release builds would show "Map unavailable"` before any tool/build step when empty. Neither workflow ever prints the secret.
- In `frontend/fastlane/Fastfile`, added `maps_api_key` using Fastlane's existing `"is not set"` `UI.user_error!` pattern (invoked fail-fast in `android internal`, `ios internal`, and `flutter_args`), passed `--dart-define=MAPS_API_KEY=...` in `flutter_args(app)`, and passed native iOS build setting `xcargs: "MAPS_API_KEY=#{Shellwords.escape(maps_key)}"` to `build_app` so Xcode resolves `$(MAPS_API_KEY)` in `ios/Runner/Info.plist` across `Release-customer`, `Release-console`, and `Release-employees` while Android Gradle reads `ENV["MAPS_API_KEY"]`.
- Wired `scripts/test_maps_api_key_release.sh` cleanly into the existing script test runner without editing out-of-lane files: `scripts/run_script_tests.sh` automatically discovers and executes every `scripts/test_*.sh`.
- Documented `MAPS_API_KEY` (purpose, GCP API/package/SHA-1/bundle-ID restrictions, Android/iOS/Dart read sites, and fail-closed behavior) in `frontend/docs/STORE_TESTING.md` §2.3 and referenced it in `frontend/docs/CI_CD.md`.

## Changes per commit (message only — NO 40-char SHAs)
1. `ci(mobile): pass and guard MAPS_API_KEY in Android release workflow (MAPS-CI)` — `frontend/.github/workflows/build-apk.yml`
2. `ci(mobile): pass and guard MAPS_API_KEY in store testing and Fastfile (MAPS-CI)` — `frontend/.github/workflows/store-testing.yml`, `frontend/fastlane/Fastfile`
3. `docs(mobile): document MAPS_API_KEY secret and restrictions in mobile CI docs (MAPS-CI)` — `frontend/docs/STORE_TESTING.md`, `frontend/docs/CI_CD.md`
4. `test(scripts): verify MAPS_API_KEY release wiring and guards (MAPS-CI)` — `scripts/test_maps_api_key_release.sh`
5. `docs(maps-ci): complete MAPS-CI worklog (MAPS-CI)` — `docs/worklog/MAPS-CI.md`

## Owner actions (required before release)
- Add the `MAPS_API_KEY` secret in `omarmaarouf18/quick-delivery-mobile`.
- Restrict the key to `app.waddify`, `app.waddify.console`, `app.waddify.employees` with the **Play upload and Play app-signing SHA-1s**, plus the three iOS bundle IDs.
- Run the first build with `workflow_dispatch` before `make release`.

## Verification
- `bash scripts/test_maps_api_key_release.sh` — PASS (all 8 assertions pass across `build-apk.yml`, `store-testing.yml`, and `Fastfile`).
- `ruby -c frontend/fastlane/Fastfile` — PASS (`Syntax OK`).
- `/home/omarmaarouf/go/bin/actionlint frontend/.github/workflows/store-testing.yml` — PASS (0 errors/warnings).
- `/home/omarmaarouf/go/bin/actionlint frontend/.github/workflows/build-apk.yml` — zero issues in newly added lines/steps (pre-existing shellcheck `info`/`style` notices remain on lines 78, 131, 242).
- `make check` — PASS (`scope: full`, all script tests including `test_maps_api_key_release.sh` and `test_apk_channel.sh`, Go/contracts/docgen/gitleaks, `flutter analyze`, and all `1510` Flutter tests pass).

## Unverified
- **Real release / store testing run in GitHub Actions** (`build-apk.yml` and `store-testing.yml` against `omarmaarouf18/quick-delivery-mobile` with the real `MAPS_API_KEY` secret): cannot be triggered locally or from `agent/*`; owner runs `workflow_dispatch` after adding the secret.

## Follow-ups / out-of-lane findings
- none

## Open questions
- none
