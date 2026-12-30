# Worklog: APP-CHECK — Refuse apps that are not signed with our keys

## Task and scope
- Task ID: APP-CHECK
- Item IDs covered: issue 28 (the "modified app" part)
- Allowed paths: `services/api-gateway/**` (with `go.mod`), `frontend/lib/**`, `frontend/test/**`, `frontend/pubspec.*`, `infrastructure/**` (gateway environment, monitor), `docs/runbooks/**`, `docs/README.md`. No lane was written in the request; these are the paths the change needs, hot paths included.
- Agent branch: `claude/project-thread-yzmqzp`, from the integration branch

## Decisions taken
- Firebase App Check, not a signature or key that the app reports itself: a modified app can copy those.
- Play Integrity with "PLAY_RECOGNIZED" not required, so that APKs from GitHub and dev builds pass by their registered certificate.
- DeviceCheck on iPhone, not App Attest: no new entitlement, so the signing profiles stay as they are.
- `off`, `monitor` and `enforce`, `off` by default: installed apps send no proof yet.
- One switch for all platforms. The platform is only what the caller says, so an exception for iPhones would let everybody in.
- The app does not wait for the token until the server asks for it, so the start stays as fast as before.
- The monitoring check gets a key of its own that only reads and signs in.
- New dependencies: `golang-jwt/jwt/v5` in the gateway (already used by the other services) and `firebase_app_check` 0.4.8, from the FlutterFire release the app already uses.

## Changes per commit (message only — NO SHAs)
1. `feat: refuse apps not signed with our keys, off by default (#28)`

## Verification
- `make check` — see the final report of the task

## Unverified
- A real token from Google or Apple: no Android phone, iPhone or Firebase console access here. The gateway was tested with tokens signed by a test key; Google's real key set was read once and has the expected form.
- That Google refuses an APK re-signed with another key under the settings of the runbook. Step 5 there tests it, and must pass before `enforce`.
- An Android or iOS build with the new plugin.

## Follow-ups / out-of-lane findings
- iPhone builds have no `GoogleService-Info.plist`, so `enforce` would lock out all iPhones.
- For the owner to fold: `docs/frontend/STATUS.md` (`core/app_check.dart`, `services/app_check_setup.dart`) and the known open item on #28 in `AI_CONTEXT.md`.

## Open questions
- none
