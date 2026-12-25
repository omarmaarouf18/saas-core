# Worklog: RESTORE-SIGN-IN — sign-in restored on a new Android device, server part (issue #63)

## Task and scope
- Task ID: RESTORE-SIGN-IN
- Item IDs covered: issue #63, server part only. The app part follows.
- Allowed paths (lane from the task prompt): the issue names no server paths. Touched:
  `services/auth-service/**`, `docs/APPLICATION_MAP.md` (generated), and the hot paths
  `shared/infra/docgen/generator.go` (4 new rows and the logout row in `KnownEndpoints`, nothing else), and
  `infrastructure/` (the two variables below in the three compose files and `.env.example`). The owner granted
  hot-path edits for this batch of issues.
- Agent branch: `claude/restore-sign-in`, created from `logic-exploitation`.

## Why this shape
Android's restore key is a WebAuthn key pair. The app stores no token of ours: Android moves the private key to the
new device and the server keeps the public key, which it can delete at any time.
Sources: https://developer.android.com/identity/sign-in/restore-credentials-implementation ,
https://support.google.com/googleplay/android-developer/answer/17492799 (both read 2026-12-25).

## Decisions taken
- No new dependency. The checks for the one key type and format that Android sends are in `internal/restorekey`.
- The key replaces the password and the 2FA code: Google requires a sign-in without any tap.
- The key is not used up by a sign-in, since the old device may still hold it.
- Everything that ends all sessions of a user (password reset, email change, suspension, freezing, deletion) deletes
  the user's restore keys too. If that delete fails, the action is refused with 503, like a failed revocation.
- Logout deletes only the key it names. The other devices keep theirs.
- A restore key never reopens an account that is waiting for deletion. That takes a normal sign-in.
- The newest 10 keys per user are kept, without an expiry date.
- The feature is off until both variables below are set. Until then the endpoints answer 503.

## Configuration (auth-service)
| Variable | Value |
|---|---|
| `RESTORE_KEY_RP_ID` | A domain we own, without `https://`. Changing it later makes every existing key useless. |
| `RESTORE_KEY_ORIGINS` | Comma-separated `android:apk-key-hash:<unpadded base64url SHA-256>` of the **Play App Signing** certificate of each app. Never a debug certificate in production. |

## API contract for the app
All are `POST` under `/api/v1/auth/restore-key/`.

| Endpoint | Body | Answer |
|---|---|---|
| `register/options` (signed in) | none | 200: the `requestJson` for `CreateRestoreCredentialRequest` |
| `register` (signed in) | `{"credential": <responseJson>}` | 201 `{"status":"success","credential_id":"..."}` |
| `login/options` | none | 200: the `requestJson` for `GetRestoreCredentialOption` |
| `login` | `{"credential": <authenticationResponseJson>}` | 200: the same body as `POST /auth/login` without 2FA |

- `credential` is the JSON object Android returned, not a string.
- A challenge works once and for 5 minutes.
- `401` with `code` `restore_key_invalid` on `login`: clear the local key and show the login page.
- `403` on `login`: the account is suspended, or it belongs to a closed business.
- `503` with `code` `restore_keys_disabled`: skip the feature silently. Any other `503`: try again later.
- `POST /auth/logout` takes an optional `{"restore_credential_id":"..."}`. The app must also call
  `clearCredentialState` with `TYPE_CLEAR_RESTORE_CREDENTIAL`.
- Register a new key after every normal sign-in, and once after a restore, so that the new device has its own.

## Changes per commit (message only — NO SHAs)
1. `feat(auth): sign in on a new Android device with a restore key (server part of #63)`

## Verification
- `go vet ./...` and `go test ./...` for auth-service, real MongoDB — PASS
- Fuzzing the key parser for 15 seconds — PASS
- `make check` — see the pull request

## Unverified
- No real Android device has produced a key for this server yet: the tests build the messages themselves, following
  the WebAuthn format. The app part has to prove it on two phones.
- The Docker staging stack (Release Gate E2E) was not run locally.

## Follow-ups / out-of-lane findings
- To turn the feature on, set both variables in the production `.env`. The compose files already pass them on.
- The app part: `androidx.credentials` 1.5.0 or newer, a method channel, create after sign-in, read on first launch,
  clear on logout. Needs Android 9 and Google Play services 24.22 or newer.
- Google exempts apps that are permanently private to an organization. An app on the public store has no such way out,
  so plan it for all three.

## Open questions
- Which domain becomes `RESTORE_KEY_RP_ID`? It should be the one that stays with the brand.
- The certificate hashes exist only once the apps are created in Play Console.
