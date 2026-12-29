# Worklog: FORCE-UPDATE — Fix forced-update version gate faults before enforcement

## Task and scope
- Task ID: FORCE-UPDATE
- Item IDs covered: issue 7
- Allowed paths (lane from the task prompt):
  - `services/api-gateway/internal/middleware/version_gate.go`, `version_gate_test.go`
  - `services/api-gateway/internal/version/version.go`, `version_test.go`
  - `frontend/lib/features/auth/update_required_page.dart`, `update_gate.dart`
  - `frontend/lib/l10n/app_en.arb`, `app_ar.arb`, `app_localizations.dart`, `app_localizations_en.dart`, `app_localizations_ar.dart`
  - `frontend/test/features/auth/update_required_test.dart`
  - `frontend/.github/workflows/build-apk.yml`
  - `infrastructure/deploy/monitor/hostcheck.sh`, `infrastructure/deploy/monitor/test/hostcheck-local.sh`, `infrastructure/deploy/monitor/test/fake_api.py`
  - `scripts/test_apk_channel.sh`
  - `docs/adr/0018-client-app-semantic-versioning-and-enforcement-gate.md`, `docs/DEPLOYMENT.md`, `docs/worklog/FORCE-UPDATE.md`
- Agent branch: `agent/FORCE-UPDATE-force-update-fixes`, from the integration branch with PR 142 in it. The two `auth_update_*` goldens were added to the lane.

## Decisions taken
- Exempted `/admin` and `/admin/*` unconditionally in `VersionGate` (preserving `/administrator` gating) and exempted exact `/api/v1/chat/ws`, `/api/v1/chat/attachments/view` and `/api/v1/notifications/stream` only when `X-App-Version` is absent.
- Added `PlatformVersions.DownloadURLFor(client string) string` in `services/api-gateway/internal/version/version.go` without altering `DefaultVersions`, stored schema, admin endpoints, or `ValidateDownloadURL`.
- Replaced `fmt.Fprintf` JSON formatting in `VersionGate` with an `encoding/json` helper (`writeUpgradeRequired`) keeping exact fields (`current_version` omitted when `X-App-Version` is absent) and updating the below-minimum message.
- Replaced `kFallbackDownloadUrl` in `update_required_page.dart` with `fallbackDownloadUrl([AppClient? client])` using `AppClient.current` so fallback links match the running app (`waddify.apk`, `waddify-console.apk`, `waddify-employees.apk`). Left `update_gate.dart` unchanged as it needed no changes.
- Updated only `updBody` in `app_en.arb`, `app_ar.arb`, and the three generated `app_localizations*.dart` files (doc comment and getters) to avoid conflicting with an open PR editing the same l10n files. Note: installs of 3.0.0 and older keep their old page text because that copy is compiled into the installed app; only the server-sent `download_url` changes for them (pointing legacy single-app installs to `/releases/latest` with Arabic and English instructions).
- Updated `frontend/.github/workflows/build-apk.yml` to generate release notes via heredoc into `$RUNNER_TEMP/release-notes.md` and pass `--notes-file` to `gh release create`, with Arabic (Egyptian style), English, and the existing technical summary.
- Added `header = "X-App-Version: 999.0.0"` to the stdin curl config in `probe_get` (`infrastructure/deploy/monitor/hostcheck.sh`) and added a corresponding 426 check in `fake_api.py` and `hostcheck-local.sh`.
- Extended `scripts/test_apk_channel.sh` to verify all three `DownloadURLFor` URLs in `version.go` and that `build-apk.yml` builds each into `dist/`, and updated its header comment.

## Changes per commit (message only — NO SHAs)
- fix(gateway): make the forced update safe to turn on (#7)

## Verification
- Gateway in a throwaway copy of the production stack, with enforcement on. Old gateway: `/admin/version` with the console's certificate 426, chat socket 426, notification stream 426. New gateway: 401, 401 and 400, the answers of the pages themselves; a normal call without a version still gets 426; each app gets its own link and the old app gets the release page.
- `services/api-gateway`: `go vet` and all tests. `scripts/test_apk_channel.sh`. `infrastructure/deploy/monitor/test/hostcheck-local.sh`.
- `frontend`: analyzer and all tests. Only the two `auth_update_*` goldens changed. They were rendered with Flutter 3.44.6; CI pins 3.44.9. All other goldens came out byte-identical, so no difference is expected.

## Unverified
- The new release notes appear only with the next app release. Until then the release page has no instructions.
- `build-apk.yml` was checked for syntax only, not run.

## Follow-ups / out-of-lane findings
- Order for the owner: merge and deploy, publish an app release, look at the release page, and only then turn enforcement on.
- A `download_url` set in the console now reaches old installs only; the three current apps always get their own GitHub link. Change `DownloadURLFor` when the apps move to Google Play.

## Open questions
- none
