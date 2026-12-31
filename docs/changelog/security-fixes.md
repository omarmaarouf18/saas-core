# Security Fixes Changelog

This file tracks historical entries for the primary category: **Security Fixes Changelog**.

## Cash Reports Are Bounded and Compared with the Price (COD-CASH-GUARD, ADR-0007, SEC-09)

- **Implementation Detail**: `actual_cash_amount` below 0 or above 1,000,000 is refused with 400; an amount near the float limit used to become infinity in the database and emptied the owner's whole order list. Cash that is not the price the apps show completes the job and sets `cash_review` for the owner and the console, and never blocks the courier. Zero still means that no amount was reported. The gates now run Go tests through `scripts/go-test-noskip.sh`, which fails on any skipped test. There is still no proof of delivery.
- **Commit SHA**: ``68578123db2d479c0d96967060a65c2343417405``
- **Related Commit SHAs**: ``85bb69086226053d5d879a62817852ee3039afef`` (gates fail on skipped tests)
- **Verification**: per worklog (`TestCompleteJob_CODCashGuard` fails on the old handler, all Go suites with nothing skipped, `make check`; no real phone). The console has no name for `cash_review` yet.
- **Worklog**: [docs/worklog/COD-CASH-GUARD.md](../worklog/COD-CASH-GUARD.md)

## Revoked Tokens Stay Revoked When Redis Loses Its Data (REVOKE-GEN)

- **Implementation Detail**: Revocations live only in Redis, so an empty Redis made a revoked token valid again. The key `jwt:store_generation`, shared with the weft chat, marks the store: when it is lost, every token issued before the loss is refused. The first deployment signs nobody out. The Redis step before a release is in `docs/DEPLOYMENT.md`, "Revocation marker in Redis".
- **Commit SHA**: ``3b044e242d5d6d422fdd2500fd963ddd01dbc55d``
- **Verification**: per worklog (`TestLostRevocationsStayRevoked`, `TestExistingMarkerCounts`, `TestUnreadableMarkerIsALoss`, `make check`; the production Redis was not read, and it was not run together with the weft chat).
- **Worklog**: [docs/worklog/REVOKE-GEN.md](../worklog/REVOKE-GEN.md)

## One MongoDB User per Service (MONGO-USERS, SEC-17)

- **Implementation Detail**: Every service reads `<NAME>_MONGO_URI` and falls back to `MONGO_URI`, so each can be switched, and switched back, alone. `infrastructure/deploy/mongo-users.sh` makes users that have `readWrite` on one database. The release alone changes nothing: the owner switches the services with `docs/runbooks/MONGO-USERS.md`.
- **Commit SHA**: ``02d29ae01c54a391f29456e5e54dc19beeb2ca34``
- **Verification**: per worklog (`tests/e2e` as root and as the five users with the same result, `scripts/test_mongo_users.sh`; nothing ran on the production server).
- **Worklog**: [docs/worklog/MONGO-USERS.md](../worklog/MONGO-USERS.md)

## Admin Access Is Given on the Server Only (CONSOLE-ADMIN-1, ADR-0033)

- **Implementation Detail**: No endpoint makes an admin any more, and an admin cannot renew another admin's token, because that returned the token to the caller. Admins are made with `onboard-reviewer` on the server. An admin can still renew their own token and stop or demote another admin.
- **Commit SHA**: ``8c5ce21b10835e6edeb85ac86efe907d4080b665``
- **Verification**: per worklog (`TestTeam_AdminIsServerOnly`, `make check`; `tests/e2e` was not run).
- **Worklog**: [docs/worklog/CONSOLE-ADMIN-1.md](../worklog/CONSOLE-ADMIN-1.md)

## Console Sign-In Needs an Authenticator App and the Token (CONSOLE-TOTP, ADR-0033, #125)

- **Implementation Detail**: Console sign-in now takes a 6-digit TOTP code from any standard authenticator app first (no username prompt) and then the token of the same person, exchanging them for a session of at most 12 hours stored as a digest. Token and app secret are made together and shown once, with the secret encrypted under `OTP_AES_KEY`; admins register their app and renewals on the server only (`onboard-reviewer`, with 8 single-use backup codes). Tokens from before this change keep working alone until renewed or expired (90 days), and Caddy `basic_auth` stays until everyone has signed in with a code. The console side is in `kyc-reviewer-console` (PR 11, serving nothing beyond the sign-in page before sign-in) and is not released yet; `auth-service` has to be released first.
- **Commit SHA**: ``07e88d01f1a57970c4cb8adc413f04103bd2a386``
- **Verification**: per worklog (`make check`, `hostcheck-local.sh` section 19, `TestConsoleGate_*` with `-race`, `TestSecurity_ReviewerRateLimitBypass`, the seven console parts of `TestContract_AuthService`, and the auth-service, console and weft chat images together on a local network). Not checked: a real authenticator app on a phone, the whole e2e suite against a full stack with both new images, and production.
- **Worklog**: [docs/worklog/CONSOLE-TOTP.md](../worklog/CONSOLE-TOTP.md)

## Employees No Longer Write to the Activity Log (REMOVE-EMPLOYEE-ACTION, BE-09, #15)

- **Implementation Detail**: `POST /auth/employee/action` let an employee append any text to the owner's activity log, even one that looked like a system entry. The endpoint is gone and answers 404. Entries already written are kept.
- **Commit SHA**: ``8d030fabb03a1e04f269f896b17f8ead90821ef2``
- **Verification**: per worklog (`TestAuth_RegisterRoutes` keeps the route unregistered).
- **Worklog**: [docs/worklog/REMOVE-EMPLOYEE-ACTION.md](../worklog/REMOVE-EMPLOYEE-ACTION.md)

## Refused Chat Tokens No Longer Lock Reviewers Out (REVIEWER-LOCKOUT)

- **Implementation Detail**: chat-service tried every customer JWT as a reviewer token, and auth-service locks an address after three refusals. A token shaped like a JWT is now refused before that call, and auth-service counts failures relayed under the `chat-service` certificate per end client, outside the global ceiling. The weft port still sends no client address, so made-up tokens there can lock reviewers out of the chat, but not out of the console.
- **Commit SHA**: ``2385b6867532d55b730ca2907225aa2a543eeadb``
- **Verification**: per worklog (`TestUserJWTNeverReachesReviewerVerify`, `TestRelayedReviewerFailuresStayWithTheirClient` fail on the old code and pass with the fix).
- **Worklog**: [docs/worklog/REVIEWER-LOCKOUT.md](../worklog/REVIEWER-LOCKOUT.md)

## Internal Error Text Stays Out of Client Responses (USER-ERRLEAK, #10)

- **Implementation Detail**: user-service bodies that carried `err.Error()` now have a fixed message, a stable `code` and a `request_id`; the full error is only logged. `role mismatch` gains the code `role_mismatch`, a payout above the balance answers `insufficient_balance` without amounts, and rejecting a payout whose wallet is missing answers 500 instead of 409.
- **Commit SHA**: ``1b216fc63124b947eacf0465188b69e7fc1c559b``
- **Verification**: per worklog (a test scans the user-service handlers). The reviewer console was not checked for code that matches the old texts.
- **Worklog**: [docs/worklog/USER-ERRLEAK.md](../worklog/USER-ERRLEAK.md)

## Inter-Service Query Strings Built with url.Values (URL-VALUES, #31)

- **Implementation Detail**: All 17 inter-service calls that carry a query value now use `url.Values`; nine of them put the raw value in the URL before. One value came from the client: a job participant could open made-up chat channels such as `job:<id>&x=1`. Those names are now refused.
- **Commit SHA**: ``44545c4e4bedbb428db7bcc8d7bdc22a2ef6cb75``
- **Verification**: per worklog (new tests with reserved characters fail on the base commit and pass with the change).
- **Worklog**: [docs/worklog/URL-VALUES.md](../worklog/URL-VALUES.md)

## App Rejects Dot-Segment Deep Links and Sends Token Field Names (FE-DEEPLINK-IDS, #33, #35)

- **Implementation Detail**: An announcement link whose id is `.` or contains `..` opens nothing, the same rule as the server. Request fields that carry a session token are now sent as `*_token` (`tenant_token`, `requester_token`, `user_token`, `rated_by_token`). The server must keep the old names until apps older than this change are no longer supported.
- **Commit SHA**: ``701c350ca4f06b654f55befd1c5eb6bc475f4b16``
- **Verification**: per worklog (`frontend/test/providers/token_field_names_test.dart`). Not run on a device.
- **Worklog**: [docs/worklog/FE-DEEPLINK-IDS.md](../worklog/FE-DEEPLINK-IDS.md)

## Encrypted Documents Name Their Key (DOC-ENCRYPT-MARKER, #20)

- **Implementation Detail**: New encrypted files start with a 16-byte authenticated header (magic, version, key id), so `encrypt-documents` no longer encrypts twice after a key change. The tool takes the previous key from `DOCUMENT_ENCRYPTION_KEY_OLD`, refuses files it cannot identify before any write, and replaces files atomically. Old files stay readable. Procedure: `docs/runbooks/BACKUP-RESTORE.md`. The weft chat stores attachments in its own format, so a key change needs a separate step there.
- **Commit SHA**: ``a8a3565bb6af77b5aacba131606fbf81db458ad6``
- **Verification**: see [PR 72](https://github.com/omarmaarouf18/saas-core/pull/72); the runbook commands were not run on the production VM.
- **Worklog**: [docs/worklog/DOC-ENCRYPT-MARKER.md](../worklog/DOC-ENCRYPT-MARKER.md)

## Test Payment Bypass Only in Local and Test (PAY-BYPASS-ENV, #53)

- **Implementation Detail**: user-service refuses to start with `ALLOW_TEST_PAYMENT_BYPASS=true` unless `APP_ENV` is `local` or `test` (`services/user-service/internal/config/config.go`). Before, only an exact `production` was refused.
- **Commit SHA**: ``4cac7e5963aca9401253fd6996b0e80ff76c7671``
- **Verification**: per worklog (`TestLoad_AllowTestPaymentBypass` fails on the old code for `Production`, `prod` and `staging`, and passes with the fix).
- **Worklog**: [docs/worklog/PAY-BYPASS-ENV.md](../worklog/PAY-BYPASS-ENV.md)

## Negative Prices, One-Time Codes, Email Change and Courier Positions (SEC-WEFT-BACKPORT)

- **Implementation Detail**: Four findings from the weft ports. A proposed price must be positive, and wallet amounts must not be negative. `POST /auth/email-change/request` needs the current password and the old address gets a notice. A correct password no longer clears the count of wrong one-time codes, and a client IP address is locked for 15 minutes after 50 failures in 15 minutes. `GET /users/employees/available` gives customers approximate positions without courier ids. Apps older than this change cannot change the email until they update.
- **Commit SHA**: ``c668033d9c04cd370973ffbc9ef7f55c14a6eb90``
- **Verification**: per worklog (new handler tests fail on the base commit and pass with the fix; Flutter suite of 1523 tests). `tests/e2e` was not run locally.
- **Worklog**: [docs/worklog/SEC-WEFT-BACKPORT.md](../worklog/SEC-WEFT-BACKPORT.md)

## Chat Service Hardening (CHAT-HARDEN, #10, #22, #26, #32, #38)

- **Implementation Detail**: The token cache is capped at 10,000 entries with eviction. `BroadcastLocation` accepts only `job:<id>` and `fleet:<id>` channels and valid coordinates. Ticket and attachment errors have stable bodies with a `code`. `TestComplaintRoutingConcurrency` lost its retry loop, and the unused `onboard-agent` tool was deleted.
- **Commit SHA**: ``30e4762e3a0877ed683f4bbf494582aea79ed858``
- **Verification**: per worklog (chat-service tests, the concurrency test 20 times with `-race`, `make check`).
- **Worklog**: [docs/worklog/CHAT-HARDEN.md](../worklog/CHAT-HARDEN.md)

## Backend Hardening Follow-Ups (BE-HARDEN items 1-7)

- **Implementation Detail**: (1) The gateway passes upstream 5xx answers through unchanged. (2) notification-service keeps working without Redis or Mongo instead of panicking. (3) New internal route `POST /auth/internal/device-token/unregister` for stale push tokens; the old call always got 401. (4) The admin job list masks recipient phones; the audited job detail does not. (5) Admin 500 answers no longer carry store errors. (6) `scripts/staging_up.sh` registers its secrets as GitHub Actions log masks. (7) auth-service and user-service refuse the published dev `DOCUMENT_ENCRYPTION_KEY` outside local/test.
- **Commit SHA**: ``de93dd1c5f066836a48de0178ca6bcd0293b5fe4``
- **Related Commit SHAs**: ``c998332e90f9fcf1e23d4d7fe25d31d6e6de8681`` (item 1), ``2b309cc59dc20cfebe46b4c888c5ec22e3b16214`` (item 2), ``91fbd5a15aa07b1b0769eef61b645f9ab3e37c8a`` (item 3), ``9ed7f8cfa8cccf88f2e324cdf3fda18c50ec4340`` (item 4), ``7ae1012dee1f1b70d8fb91315b71827bd3967173`` (item 5), ``eb3e83dfd0dde1ffcc94c529da3c4edcbd847562`` (item 6), ``2ae0287b178d2e66f08c9fd4bd7e447ead751037`` (item 7)
- **Verification**: per worklog (each item has a test that fails before the change and passes after it).
- **Worklog**: [docs/worklog/BE-HARDEN.md](../worklog/BE-HARDEN.md)

## Chat and User Services Refuse a Bad Document Key Outside Local/Test (KEY-FAILFAST)

- **Implementation Detail**: Follow-up to SEC-QUICK so auth, chat and user apply one rule: an unusable encryption key is a startup failure whenever `APP_ENV` is not `local`/`test` (trimmed, case-insensitive; unset defaults to `production`).
  - **chat-service config**: `config.Load` now refuses an empty, non-hex, wrong-length (not 32 bytes) or published-dev attachment key (`ATTACHMENT_ENCRYPTION_KEY`, falling back to `DOCUMENT_ENCRYPTION_KEY`). The error names the variable used and never contains the key; `cmd/main.go` already treats a `config.Load` error as fatal.
  - **chat-service handler**: `NewChat` no longer stores a typed-nil `*LocalStorage` in the `storage.Storage` interface (which made every attachment upload/view panic). On storage init failure it logs once and leaves a true nil interface; `UploadTicketAttachment` and `ViewAttachment` answer 503 `attachment_storage_unavailable` via `handlerutil.WriteSafeError`. The temp-dir fallback is kept for local/test only.
  - **user-service config**: a `ValidateDocumentEncryptionKey` failure is fatal for every non-local/test `APP_ENV`, not only an exact `production`; local/test keep the warning and 503 `photo_storage_unavailable`.
  - Follow-up (not changed): `ALLOW_TEST_PAYMENT_BYPASS` in user-service still uses the exact `== "production"` comparison — see `AI_CONTEXT.md` → Known open items.
- **Commit SHA**: ``c0720c03acfa1268725d2072f7d422a71a3ab8d1``
- **Verification**: per worklog (before/after runs: `TestLoad_RefusesInvalidAttachmentKeyOutsideLocalTest`, `TestNewChat_StorageInitFailureLeavesNilInterface`, `TestAttachmentHandlers_StorageUnavailable_503`, user `TestLoad_DocumentEncryptionKey`; `make check`, gofmt, go vet, unfiltered gosec and `make docs-check` clean). Released to `main`; production VM verified before release (`DOCUMENT_ENCRYPTION_KEY` 64 hex, `APP_ENV=production`) and chat/user healthy after deploy with no config or storage errors in the chat log.
- **Worklog**: [docs/worklog/KEY-FAILFAST.md](../worklog/KEY-FAILFAST.md)

## Storage Traversal Guard, Device-Token Body Cap & Empty Document Key Refusal (SEC-QUICK)

- **Implementation Detail**: three small security fixes (issues #27, #30, #29).
  - **#27 storage traversal guard** (`shared/infra/storage/storage.go`): the prefix check now requires a trailing separator, so a sibling directory sharing the base's prefix (e.g. `../001-evil/x` against base `001`) is rejected. One unexported `resolveInBase` helper does the Abs/Join/Clean and separator-aware check for `Upload`, `OpenFile` and `Delete`; an empty or `.` key (the base directory itself) is rejected everywhere.
  - **#30 internal device-token unregister body cap** (`services/auth-service/internal/handlers/internal_device_token.go`): the body is wrapped in `http.MaxBytesReader` at 4 KiB, applied after the method and internal-token checks (an unauthenticated caller still gets 401 without the body being read). An oversized body answers 413 `request body too large`; a malformed body stays 400.
  - **#29 empty document key**: `storage.createDocAEAD` returns an error for an empty, non-hex or wrong-length key whenever `APP_ENV` is not `local`/`test` (an empty `APP_ENV` counts as non-local), and auth-service `config.Load` refuses an empty or published-dev `DOCUMENT_ENCRYPTION_KEY` for every non-local/test `APP_ENV` (trimmed, case-insensitive), not only an exact `production`.
  - Out-of-lane findings (chat typed-nil storage panic, user-service exact-`production` check) were fixed by KEY-FAILFAST.
- **Commit SHA**: ``c3cbd7f0d17efbcb083b1a4136c2e24df35711dc``
- **Verification**: per worklog (before/after runs: `TestLocalStorage_RejectsSiblingPrefixEscape`, `TestUnregisterStaleDeviceToken_BodyCap`, `TestCreateDocAEAD_EnvironmentRules`, `TestLoad_RefusesEmptyDocumentEncryptionKeyOutsideLocalTest`; gosec 0 issues on auth-service; `make docs-check` fresh; `make check` PASS). Production `.env` verified on the VM on 2026-11-23 during the KEY-FAILFAST release (`DOCUMENT_ENCRYPTION_KEY` 64 hex, `APP_ENV=production`).
- **Worklog**: [docs/worklog/SEC-QUICK.md](../worklog/SEC-QUICK.md)

## Reviewer Console Operations API, Edge Security & Fail-Closed Version Store (ADMIN-API, ADMIN-API-FIX)

- **Implementation Detail**: Secured reviewer operations console (`kyc.logiclinkeg.tech`): enforced HTTP basic_auth with bcrypt in Caddy edge proxy, blocked external `/admin/*` gateway access via client certificates (`ADMIN-API-FIX`), stripped incoming client `X-Internal-Token` headers, forwarded client IP via `X-Console-Client-IP` to prevent rate-limit bypasses, and made `api-gateway` platform version store MongoDB-backed and fail-closed.
- **Commit SHA**: ``2263a51628b4e5d99bb5f8f42b9051c0b7ac6b8d``
- **Verification**: per worklog (`TestE2E_AdminConsoleEndpoints` PASS covering all edge security, cert, and audit checks).
- **Worklog**: [docs/worklog/ADMIN-API.md](../worklog/ADMIN-API.md)

## Go Dependency Vulnerability Triage & Module Upgrades (DEPS-VULN)

- **Implementation Detail**: Triaged vulnerabilities with `govulncheck` and upgraded Go dependencies across microservices. Aligned `mongo-driver/v2` to v2.8.0 across all microservices and upgraded `x/crypto` from v0.54.0 to v0.55.0, `x/text` from v0.40.0 to v0.41.0, and `klauspost/compress` from v1.17.6 to v1.18.7. Documented triage analysis in `docs/security/VULN-TRIAGE-2026-10.md`. Upgrading `x/crypto` to v0.56.0 was left open pending Go version directive alignment across modules.
- **Commit SHA**: ``409655540ede37c622674148bc2cec3f4fef1b0d``
- **Verification**: per worklog (`govulncheck` reported 0 vulnerabilities called by application code; uncalled indirect findings documented; all module test suites pass).
- **Worklog**: [docs/worklog/DEPS-VULN.md](../worklog/DEPS-VULN.md)

## Email-Change Revocation, Store Error Visibility & COD-Only Guard (SEC-PAY)

- **Implementation Detail**: Updated email change confirmation (`POST /auth/email-change/confirm` in `services/auth-service/internal/handlers/auth.go`, initiated via `/auth/email-change/request`) to revoke all existing user sessions upon email change (SEC-07c). In `services/user-service/internal/store/mongodb.go`, surfaced store errors in non-money paths (`CreateService`, startup config/seed, courier stale lock self-heal, admin subscription activation) while swallowed store errors in money paths (escrow, deposits, payouts, ledger entries) were surveyed and left unfixed (deferred to future money task). Added fail-closed runtime checks enforcing COD-only payment processing (`DIGITAL_PAYMENTS_ENABLED=false`) in `POST /users/jobs/track` unless bypass is enabled in local/test.
- **Commit SHA**: ``ed5f2ba1328bbf9f341647b5efba22b65cdf000f``
- **Verification**: per worklog (`TestConfirmEmailChange_RevokesOldSessions` PASS, unit and integration tests pass).
- **Worklog**: [docs/worklog/SEC-PAY.md](../worklog/SEC-PAY.md)

## Session Revocation Fails Closed on Password Reset and Suspension (SEC-07b)

- **Implementation Detail**: revoke-before-state-change in the remaining session-revocation paths (all in `auth-service`), closing the "state saved, revocation failed and was swallowed" gap. The worklog also records the round-2 owner decision: do not save a state change whose revocation failed — while Redis is down every token is already rejected by `ValidateToken`, and saving would silently re-enable the old tokens the moment Redis returns.
  - **Password reset** (`POST /auth/reset-password` phase 2): `RevokeAllUserTokens` now runs before the password update. On failure the request returns 503 `service_unavailable` with a `PASSWORD_RESET_REVOKE_FAILED` security event; the password is NOT changed and the reset token is NOT consumed, so the holder can retry. Before, the password was saved first and a revocation failure was only logged — leaving the new password with the old sessions still alive.
  - **Account suspension** (`POST /auth/accounts/{id}/suspend`, reviewer-only): the target — and, when the target is an owner, every employee — is revoked before the CAS `SuspendUser`. Any revocation or employee-lookup failure aborts the whole suspension with 503 (`ACCOUNT_SUSPEND_REVOKE_FAILED`); nothing is persisted.
  - **Freeze** (`POST /auth/employee/toggle`): a revoke failure now returns 503 `service_unavailable` (was 500 `internal_error`) via `handlerutil.ErrCodeUnavailable`.
  - **Staff list** (`GET /auth/employees`): `store.GetEmployeesByOwner` now returns `([]*models.User, error)`; a lookup error fails closed with 500 `internal_error` instead of a false `200 []` that hid the staff.
  - **Re-revoke after save**: all three paths call `RevokeAllUserTokens` a second time after persisting (`reRevokeAfterPersist`). It is best effort — on failure it emits `*_REREVOKE_FAILED` events but the request still succeeds, because the first revocation already landed. Noted side effect: each revocation also publishes `ACCOUNT_SUSPENDED` on `account:events` (subscribers assumed idempotent — not verified).
- **Commit SHA**: ``eb834a93b2a670aa072bddf2dbbce427cbbeea67``
- **Verification**: failure injection via go-redis `ProcessHook`s on a test-owned miniredis client; the employee-lookup failure is staged with a real undecodable employee document, not a mock. Each new test was run against the pre-fix code — literal failures captured: `TestResetPassword_RevokeFailure_FailsClosed` (`expected 503, got 200`), `TestSuspendAccount_RevokeFailure_FailsClosed` (`expected 503, got 200`), `TestGetEmployees_LookupFailure_ReturnsError` (`expected 500, got 200. Body: []`); the token-minted-between-revoke-and-save race is staged for real and rejected post-fix on all three paths. `make ci` green before commits 1–5 and 7–9 (commit 6 was committed with a failing gosec G706 gate — disclosed in the worklog — and commit 7 fixes it by dropping the offending log line; not squashed (owner decision) — the merge commit message names both commits); `gofmt -l` and `go vet` clean. Unverified: a real Redis outage (failures are hook-injected), and other services' reaction to the doubled `account:events` publish. ✅

## Server-Side Phase 0 Hardening (SEC-01a, SEC-02, SEC-03, SEC-07, OBS-01)

- **Implementation Detail**: five themed fixes from task P0-SRV on the server side; BE-20 from the same pass is recorded in `bug-fixes.md`. `make ci` ran green before each of the seven code commits, and each item landed as its own commit.
  - **SEC-01a (env-example secrets)**: `infrastructure/staging/.env.staging.example` no longer ships real credentials — the previously real Mongo/Redis passwords and `JWT_SECRET`, `GATEWAY_SECRET`, `INTERNAL_SERVICE_TOKEN`, `OTP_AES_KEY`, `DOCUMENT_SIGNING_SECRET` and `DOCUMENT_ENCRYPTION_KEY` values are now `CHANGE_ME_PASSWORD` / `CHANGE_ME_64_HEX` placeholders with generation hints (`openssl rand -hex 32`, `openssl rand -base64 24`) in the file header. Companion fallout fixed inside the SEC-02 commit: `tests/e2e/e2e_helpers.go` defaults (Mongo/Redis credentials, JWT/internal tokens) now use the same fake placeholders, removing the last hard-coded real secrets from the e2e helper. (``212cb050c7a321d62615ad1deb063dfb98f659e9``)
  - **SEC-07 (freeze revocation)**: `POST /auth/employee/toggle` freeze now revokes all of the employee's sessions BEFORE the state change, with an ownership precheck so a foreign owner cannot trigger revocation; the `shared/infra/jwtutil` same-second bypass is fixed at second resolution (`<` → `<=`), fail-closed — a token minted in the same second as the freeze is also rejected (documented trade-off). (``8d563c5e165813350ea178ab7673e4a78f636195``)
  - **SEC-03 (password policy)**: new `shared/infra/passwordpolicy` — minimum 8 runes, maximum 72 bytes (the bcrypt truncation limit), and an exact case-insensitive blocklist of common passwords — wired into `Signup` and `ResetPassword`. In reset, the policy check runs after token verification and rate-limiter reset, so an invalid token keeps the generic 401 and a policy-rejected attempt does not consume the single-use reset token. A follow-up commit realigned the e2e CUJ-C expectation to "at least 8 characters". (``3bac67377b3b5cf7d0ce935e344229cd30668286``, ``c189af491545369a433a72b9a757a202b9cf9cca``)
  - **SEC-02 (admin version-config gate)**: `GET`/`PUT /api/v1/admin/version-config` now require `X-Admin-Token` backed by the new required env var `ADMIN_API_TOKEN` (fail-closed in `config.Load` and `--check-env`; deploy guidance: a value distinct from `INTERNAL_SERVICE_TOKEN`), and `X-Internal-Token` is explicitly rejected there. `download_url` is validated in `version.Store.UpdateConfig` (https only; exact host `github.com` or `play.google.com`; lookalike hosts rejected) so every caller goes through it, and a successful PUT ships a `VERSION_CONFIG_CHANGED` security event. Compose (local, staging, prod) passes `${ADMIN_API_TOKEN:?ADMIN_API_TOKEN is required}`; env examples document the variable with a placeholder; e2e reads it from the environment with the same fake `CHANGE_ME_64_HEX` fallback. Deploy prerequisite: the variable must exist in the staging/prod `.env` before deploying this branch. (``65cb9457514130a536244f7fbdecf39256a47fd5``)
  - **OBS-01 (security-event delivery)**: `ShipSecurityEvent` previously returned immediately whenever CloudWatch was disabled (the default state), so every security event silently vanished. Every event is now emitted synchronously as a structured slog JSON line on stdout regardless of CloudWatch state; CloudWatch shipping moved from one goroutine per event to a bounded queue (capacity 1000) drained by a single FIFO worker, with an atomic drop counter, a rate-limited drop warning, and enqueue-time capture of client/log group so the worker never reads the mutable `Cw*` globals (race-free under `-race`). The function signature is unchanged — all 72 call sites untouched. (``7e460315613dc8f7dd9e4a920d967780c1da52af``)
- **Commit SHA**: ``79117981f66d91f5745b54994158d60d0dc65dae``
- **Verification**: `make ci` green before each of the seven code commits (each retained gate log ends `All tests passed!` and `== pre-push gate: all checks passed ==`); `gofmt -l` empty; `go build/vet/test` green for api-gateway, shared/infra and tests/e2e. SEC-07: with the jwtutil fix reverted to `<`, both new freeze/nonce tests fail as expected. SEC-03: pre-wire failures captured literally (weak passwords accepted; a 73-byte password returned 500 `failed to hash password`). SEC-02: api-gateway unit subtests for the token lockdown (missing/wrong/unconfigured 403, internal-token-only 403), the download_url allowlist (http, lookalike host, empty and disallowed host all 400) and PUT success; literal compose-gate checks (local/prod refuse to interpolate without the var: `required variable ADMIN_API_TOKEN is missing a value: ADMIN_API_TOKEN is required`; staging example `docker compose config -q` exit 0); and a local reproduction of the release gate (`bash scripts/staging_up.sh` + `go test -v -count=1 ./tests/e2e/...`): exit 0, 22 top-level tests passed, 0 failed, `ok github.com/project/tests/e2e 8.162s`. OBS-01: `go test -race ./handlerutil/...` PASS including stdout-emission and bounded-queue drop-counting tests. Unverified: OBS-01 pre-fix proof and the CloudWatch `PutLogEvents` success path (no AWS credentials — code-path-only); the GitHub release-gate workflow was reproduced locally, not on a runner. ✅

## Security Hygiene Pass A1–A6 (Backend Leaks)

- **Implementation Detail**: six themed fixes, each verified against current code before editing.
  - **A1 (audit-log `client_ip`)**: `GET /auth/audit-log` serves `models.AuditEntryResponse` (`id/employee_id/tenant_id/action/timestamp`, no `client_ip`); `POST /auth/employee/action` echoes the same DTO. Persistence stopped with evidence: repo-wide grep showed stored `ClientIP` had zero readers (CloudWatch `ShipSecurityEvent` takes IPs at call time; F1 removed the UI), so all four assignments + the struct field are gone (old BSON docs decode fine) and the stdout audit line drops `ip=`. New `audit_log_dto_test.go` (DTO shape, echo with `RemoteAddr` set, stored-entry assert). (`f4795e910ab957c5f2b46567c08d89d167f58dbc`)
  - **A2 (credential redaction)**: new `shared/infra/redact` (`RedactURI`: drops userinfo, redacts 14 credential query keys case-insensitively, fail-closed on unparse; `PreviewToken`: 10-char prefix) adopted at all four store `Connected to MongoDB` logs + FCM `SendPush` disabled-path (was logging full device tokens; all three FCM sites share the helper). Sweep of 398 log calls: OTP `code=%s` lines all `isLocal`-gated (verified OK); emails kept as ops triage data. 6-case unit tests. (`f6884dea056f45485a15d0ccedc3465d3885e7b1`)
  - **A3 (sanitized errors)**: new `handlerutil.WriteSafeError` (server-side log with request id, `{"error": generic, "code": stable, "request_id"}`; codes `invalid_json/invalid_token/unauthorized/conflict/internal_error/service_unavailable`; status codes unchanged) + migration of ~205 sites in themed batches (user-service 117, auth 55, chat/notification/gateway rest). Kept verbatim: validator `invalid_schedule`, `insufficient withdrawable balance`, dup/state guards, `role mismatch` (test-pinned, Contains-guarded at 32 token sites), reviewer lockout, ticket state strings, version-config semver copy, `notify_error` status-only signal (new `sanitizeNotifyError`). Three tests pinned leak text (logout `jwtutil:`, WS expired/revoked, notify 500-detail) — updated to sanitized contracts except notify status which is preserved safe. Forced-failure regression test per service asserting generic+code+request_id and absence of 17 internal substrings. (`bd2250c874040f404118266d0ce03569e39c0896`, `0afa76a225ca40cead7f0a21f977961374a1acac`, `5812d5ffe4a0a83592a3979bbab814c1fe959b60`)
  - **A4 (query tokens)**: inventory — 2 purpose-scoped signed URLs (keep), 2 WS/SSE `?token=` (keep), 40 session-JWT lines across 21 handlers. New `handlerutil.BearerToken`; the 6 query-only handlers (GetUser, GetAuditLog, GetWallet, GetLedger, Subscription GET, GetJob list) accept Bearer first, query kept as marked-deprecated fallback (shipped app untouched; removal date proposed: 2 releases after the mobile app sends headers — NOT executed). Verified no configured log records query strings (gateway logs `URL.Path` only; staging Caddyfile has no `log` directive; zero `RequestURI/RawQuery` hits). Header-path tests for all 6; query tests green. (`83fe2a301ddc2a7584ee947990234993ea014d3f`)
  - **A5 (isLocal guard)**: `config.Load()` refuses `APP_ENV=local` + `CLOUDWATCH_LOG_GROUP` set. Justification: CloudWatch is wired only in the production compose (verified absent from staging/local), so local+CloudWatch is a prod-observed instance serving `dev_otp`. Secret sniffing rejected (staging runs local with real secrets by design, verified in `.env.staging`). Staging/local untouched; loud isLocal log pre-exists in `NewAuth`. Refuse/allow tests; `--check-env` inherits via `Load()`. (`5fb7e6ac0ea0333c8b9e380b6deb4fa44e0037b7`)
  - **A6 (response DTOs)**: every candidate verified against frontend reads first — including a caught near-miss (notification push reads `device_tokens` via internal `GetUser`, so the strip is audience-conditional: end-user callers lose `device_tokens`+`tenant_id`, internal callers keep them; `tests/contracts` AST guards keep passing). Also stripped: employee `actual_cash_amount`, wallet/ledger/subscription echoes via new DTOs (reviewer fields stay on admin endpoints), chat `attachment_key` (`json:"-"`; store uses explicit BSON map), notification routing keys at history + SSE edges (Redis fan-out keeps full structs). Kept: employees-list email (roster), service tenant/pricing (booking), owner payout details (reviewer masking = proposal), employee owner/user IDs. Proposals: reviewer payout masking, GetUser doc-key/parser gap (slot-state). Key-absence test suites per service; tenant-isolation test re-anchored on balances. (`539ba235d187b8c562bd1416a22abeb96fc0d06d`)
- **Verification**: `gofmt -l` empty; per-module `go build/vet/test` green (auth/user/chat/notification/gateway/shared/infra + `tests/contracts`, which caught 2 real cross-service expectations mid-task: attachment-key upload assertion and GetUser AST guards — both resolved deliberately); `make push` pre-push gate green.

## Verify-Code Endpoint Rate-Limiting & Anti-Enumeration (ADR-0026)

- **Implementation Detail**: The new `POST /auth/reset-password/verify-code` is a brute-forceable oracle by construction (6-digit codes), so it carries the full `ResetPassword`-grade protection set, each pinned by its own test: dual-keyed `AuthRateLimiter` checks (`IsLocked` IP then email) FIRST, before any OTP comparison, on the same `a.limiter` instance (no second limiter); `RecordFailure` on both keys for wrong/expired/unknown; `Reset` on both keys for correct; byte-identical generic 401 (`invalid or expired OTP code`) for user-not-found vs wrong-code vs expired-code; success body verified field-by-field to carry no token/session/user. Threat model note (also in the ADR): the rate limiter — not code consumption — is the brute-force defense (a wrong guess provably leaves the code verifiable afterward); consumption additionally gives at-most-once verification (replay fails). The phase-2 gate (`otp_verified` + `otp_expires_at`, one generic 401) and the removal of the old distinguishable 404 branch are covered in the companion `new-features.md` entry — this entry exists separately because authorization-boundary wiring deserves its own audit trail, not because the feature entry omits it.
- **Commit SHA**: ``ccddf4e24b406d09c28d33e769c469c00a0d6659``
- **Verification**: 10 distinct cases in `services/auth-service/internal/handlers/reset_password_verify_code_test.go` (6th-wrong→429, non-consumption, counter-reset, IP-lockout-before-comparison, email-lockout, uniform-errors, no-token-body, replay, 3-subcase phase-2 gate); full `auth-service` suite green.

## Closed-Booking Audit Event (ADR-0024 Step 4, Accepted)

- **Implementation Detail**: `rejectIfTenantClosed` (`services/user-service/internal/handlers/handlers.go`) now ships `BOOKING_ATTEMPT_CLOSED_BUSINESS` via the existing `handlerutil.ShipSecurityEvent` shape (`user-service`, customer actor ID, closed-tenant target ID, client IP) on every closed-booking rejection, making "customer tried to book an expired business" queryable for analytics and security review. Test seam: package-level `shipSecurityEventFunc` defaulting to the real shipper (production never reassigns it) — required because the real shipper is a silent no-op without CloudWatch credentials and therefore unobservable in tests. `TestTrackJob_ClosedBookingAuditEvent` (`handlers/closed_status_test.go`) asserts exactly one correctly-attributed event on 402 and zero events on a healthy 201. ADR-0024 flipped Proposed → Accepted in the same commit.
- **Commit SHA**: ``0cb4be3d91ccb3a988888212e3a948f07d97dc44``
- **Verification**: New regression test passes; full `user-service` module suite re-run green (`go test ./... -count=1`, 100% pass, 0 skips). `make docs-check` passes.
- **Placement note**: filed here rather than as a third new-features entry because blocked-attempt audit logging is security observability (this file's index explicitly covers audit logging); the customer-facing gating behavior itself was recorded in `new-features.md` with the step-3 commit.

## requireTier Subscription Expiry Fail-Open Closure (ADR-0024)

- **Vulnerability**: `requireTier` (`services/user-service/internal/handlers/handlers.go`) enforced only `sub.Tier != PlanPaid` and never compared `sub.ExpiresAt` against the current time — anywhere in non-test code. Any tenant whose paid subscription had expired retained every paid capability indefinitely: service creation/updates, wallet deposits, payout requests, reconciliation resolution, live location tracking, and (via the absence of any booking-time check) the ability to accrue new customer bookings and escrow locks. `GET /users/services` additionally listed expired tenants' services to customers with no subscription cross-reference at all.
- **Fix**: Single nil-safe `Subscription.IsClosed(now)` predicate (`models.go`) now drives `requireTier`, closing all paid gates on expiry at once; the public listing filters closed tenants server-side (`ListServicesOpenOnly`); `TrackJob` rejects closed-tenant bookings with 402 before any employee/KYC/escrow work and creates no job record. Zero-`ExpiresAt` paid rows stay open (documented "no expiry" semantics preserved — no legitimate tenant is newly locked out).
- **Why this file too**: fail-open authorization on entitlement expiry is a security-boundary fix, not just a feature; the customer-facing gating behavior is recorded separately in `docs/changelog/new-features.md`.
- **Commit SHA**: ``8a500c246603b680930fdb958c101358f4b24caf``
- **Verification**: New regression tests in `handlers/closed_status_test.go` (expired-paid rejected, future/zero-expiry paid pass, missing/free/pending/cancelled rejected; expired tenant excluded from listing; closed booking 402 with no job record); full `user-service` module suite passes (159 top-level + 211 subtests, 0 skips). The pre-fix exposure is proven by the same commit's test fallout: eleven pre-existing suites booked successfully with no subscription row of any kind and only pass now with an explicitly seeded open subscription.

## ResetPassword Per-User Session Invalidation & Raw MongoDB Error Sanitization

- **Severity**: High (Session-hijacking mitigation gap & raw database error leakage; new, previously-unaudited finding distinct from original external report Finding #6)
- **Implementation Detail**:
  - **Per-User Token Invalidation Mechanism (`shared/infra/jwtutil/jwt.go`)**: Added `RevokeAllUserTokens(userID string) error` to `shared/infra/jwtutil`, which sets a Redis key `jwt:invalidated_before:<user_id>` to the current Unix timestamp with an 8-day TTL (24h token lifetime + 7-day refresh window, matching `RevokeToken` TTL logic). Updated `ValidateToken` to check `jwt:invalidated_before:<claims.UserID>` after the per-JTI denylist check and reject tokens if `claims.IssuedAt.Time` is before the stored timestamp with `jwtutil: token has been revoked`. Maintained security posture by failing closed on Redis lookup errors during verification.
  - **Password Reset Session Invalidation (`services/auth-service/internal/handlers/auth.go`)**: Updated `ResetPassword` to invoke `jwtutil.RevokeAllUserTokens(user.ID)` immediately after successful password update in MongoDB, invalidating all sessions issued prior to the reset moment.
  - **Raw Database Error Leakage Remediation**: Fixed raw MongoDB driver error leakage in `ResetPassword`. Replaced `"error": "failed to update password: " + err.Error()` with a generic user-facing message `{"error": "failed to update password"}`, logging the underlying MongoDB error server-side only (`log.Printf(...)`), matching the pattern established for Finding #6 in `UpdateProfile`.
  - **Regression Test Coverage (`shared/infra/jwtutil/jwt_test.go` & `services/auth-service/internal/handlers/auth_test.go`)**: Added `TestRevokeAllUserTokens` in `jwt_test.go` verifying invalidation timestamp storage, pre-invalidation token rejection, post-invalidation token validity, and fail-closed Redis lookup errors. Added `TestResetPassword_SessionInvalidation` and `TestResetPassword_DBErrorGenericMessage` in `auth_test.go` confirming tokens issued before password reset are rejected after reset while post-reset tokens remain valid, and verifying that MongoDB update failures return generic HTTP 500 error responses without leaking driver details.
- **Commit SHA**: ``d04e6a3830dc0df781babb8cf315c9faea4763d9``
- **Verification**: Verified via `go test ./...` in `shared/infra` and `services/auth-service` (100% pass), `go build ./...`, `go vet ./...`, and `gofmt -l .`. ✅

## AES-256-GCM Encryption at Rest for KYB/KYE Identity Documents on Local Storage

- **Implementation Detail**:
  - **Application-Level Storage Encryption (`services/auth-service/internal/storage/storage.go`)**: Enforced AES-256-GCM encryption at rest for all uploaded KYB/KYE identity documents (ID front/back, business proof, selfies). `LocalStorage.Upload()` generates a fresh 12-byte random nonce per file and encrypts raw file bytes via `cipher.AEAD.Seal(nonce, nonce, plaintext, nil)` prior to writing to disk. `LocalStorage.OpenFile()` transparently reads and decrypts ciphertext via `cipher.AEAD.Open(nil, nonce, ciphertext, nil)`, keeping reviewer-facing document viewing flows (`GetSignedURL` -> `ValidateSignedURLToken` -> `OpenFile`) fully operational without API-shape changes. Preserved strict path traversal validation (`strings.HasPrefix(absDest, absBase)`).
  - **Cryptographic Key Separation (`DOCUMENT_ENCRYPTION_KEY`)**: Added a dedicated `DOCUMENT_ENCRYPTION_KEY` environment variable and `Config.DocumentEncryptionKey` field in `services/auth-service/internal/config/config.go`, enforcing key separation from `OTP_AES_KEY`, `DOCUMENT_SIGNING_SECRET`, and `JWTSecret`. Enforced fail-fast validation in production mode (`appEnv == "production"`), returning a startup error if empty, with safe 32-byte key handling for local/test execution. Updated `infrastructure/.env.example`, `infrastructure/docker-compose.yml`, and `infrastructure/deploy/docker-compose.prod.yml`.
  - **Idempotent Data Migration Tool (`cmd/encrypt-documents`)**: Implemented a standalone CLI migration tool in `services/auth-service/cmd/encrypt-documents/main.go` to scan `STORAGE_BASE_DIR` and encrypt existing unencrypted plaintext documents in place. The tool validates AEAD tags prior to encryption; already-encrypted documents are safely skipped. Executed migration tool on existing repository sample documents (`services/auth-service/data/documents/kyb/...`), verifying 8 plaintext files were encrypted in place and confirming raw disk bytes are recognized as opaque data rather than unencrypted image/PDF headers.
- **Commit SHA**: ``b21628d916753a3eb753195e418cc297f2f99a99``
- **Verification**: Verified via `go test ./...` in `auth-service` (100% pass including `TestLocalStorage_EncryptionRoundTripAndDiskVerification` and `TestLocalStorage_ProductionModeMissingKey`), `make ci` gate, `make docs-check`, and `gosec` static security scans. ✅

## Go Stdlib Vulnerability Mitigation & Explicit Toolchain Patch Pinning (go1.26.6)

- **Implementation Detail**:
  - **Explicit Toolchain Pinning (`toolchain go1.26.6`)**: Added `toolchain go1.26.6` directive to `go.work` and all 7 `go.mod` files (`services/api-gateway`, `services/auth-service`, `services/chat-service`, `services/notification-service`, `services/user-service`, `shared/infra`, `tools/docgen`). This explicitly pins the Go toolchain patch version used for builds to 1.26.6 while retaining `go 1.26` language floor compatibility, remediating 6 recurring Go stdlib vulnerabilities (`GO-2026-6218`, `GO-2026-6090`, `GO-2026-6089`, `GO-2026-6088`, `GO-2026-5972`, `GO-2026-5026`).
  - **Dockerfile Base Image Pinning**: Updated all 5 microservice Dockerfiles (`services/*/Dockerfile`) across both `AS dev` and `AS build` multi-stage build targets to pin base image `golang:1.26.6-alpine`.
  - **CI Workflow Pinning**: Updated `.github/workflows/ci.yml` `actions/setup-go@v5` steps to pin `go-version: '1.26.6'`.
  - **Automated Drift Guard Extension**: Extended the Go Version Consistency Drift Guard in `.github/workflows/ci.yml` and `.githooks/pre-push` to enforce strict consistency for standard language floor (`1.26`), toolchain directive (`go1.26.6`), CI version (`1.26.6`), and Dockerfile base image patch versions (`1.26.6`).
- **Commit SHA**: ``277011c67ed17707f8d903a6bf8f797c7d371c80``
- **Verification**: Verified via `govulncheck` (0 vulnerabilities across all services), `go test ./...` across all 6 Go modules (100% pass), `flutter test` (189/189 pass), `.githooks/pre-push` drift guard execution, and `make docs-check`. ✅

## Production Container Non-Root Security Hardening & Native Docker HEALTHCHECK Directives

- **Implementation Detail**:
  - **Non-Root Runtime Execution (`USER appuser`)**: Updated production container stages across all 5 microservices (`api-gateway`, `auth-service`, `chat-service`, `notification-service`, `user-service`) to create a dedicated system group `appgroup` (GID 101) and system user `appuser` (UID 100). Placed `USER appuser` as the final instruction before `ENTRYPOINT`. In `auth-service/Dockerfile`, created `/app/data` with explicit `appuser:appgroup` ownership, resolving non-root permission denied errors on local file storage directory creation.
  - **Native Container HEALTHCHECK Directives**: Added Docker native `HEALTHCHECK` directives to each Dockerfile (`--interval=10s --timeout=5s --start-period=5s --retries=3`) executing `curl -f -s -k` pointing to each service's respective `/health` endpoint with fallback mTLS client cert arguments (`--cert /app/certs/<SVC>.crt --key /app/certs/<SVC>.key`).
  - **Unprivileged Port Verification**: Verified all 5 microservices listen on unprivileged ports (`8080`, `3002`, `3001`, `3004`, `3003`), confirming `appuser` binds network sockets cleanly without requiring `CAP_NET_BIND_SERVICE` or root privileges. Tested all 5 containers simultaneously on a shared Docker network, confirming `docker ps` status transitions to `healthy` across all 5 containers and `docker exec <container> id` outputs `uid=100(appuser) gid=101(appgroup)`.
- **Commit SHA**: ``a7e7ecfb2fcf634a933fc1960f9baf8eddb85cf3``
- **Verification**: Verified via local `docker build --target prod`, `docker run`, `docker inspect`, `docker ps` (all 5 containers `healthy`), `docker exec id` (UID 100), `go test ./...` across all 5 Go modules (100% pass), and `make docs-check`. ✅

## External Security & Architecture Review — Resolution Summary (2026-08-06)

This section consolidates the resolution status for all 10 findings from the external security and architecture findings report (`security-and-architecture-findings.md` on branch `logic-exploitation` @ `30ae8ce`). 9 of 10 findings have been resolved (Findings #1–#8 code-remediated; Finding #9 documented as an accepted architectural decision), and 1 finding remains explicitly open/deferred (Finding #10).

> [!NOTE]
> **Finding Severities**: Severities in the table below are quoted verbatim as assigned in the original external audit report (`🔴 High`, `🟡 Medium`, `🟢 Low`) without independent re-grading or tier reclassification.

| Finding # | Severity | Title / Area | Status | Resolution Detail & Commit SHAs |
| :--- | :--- | :--- | :--- | :--- |
| **Finding #1** | 🔴 High | KYB/KYE Review Approval Race Condition | **Resolved** | Remediated TOCTOU race condition in `ReviewKYBKYESubmissions` by adding `UpdateUserConditional` in `services/auth-service/internal/store/mongodb.go` conditioning status updates on matching `_id` AND `kyc_status`/`kye_status` equal to `pending_approval`. Returns HTTP 409 Conflict when `MatchedCount == 0`.<br>Commit SHAs: ``bb1d0099a4e536686d0206d9d6e0a91453602147``, ``b6cb5b93a9138b02be7daa3eb6cce67878d54db8`` |
| **Finding #2** | 🟡 Medium | Reviewer Auth Query-Parameter Token Fallback | **Resolved** | Hardened `authenticateReviewer` in `auth-service` to strictly require `X-Internal-Token` and `X-Reviewer-Token` HTTP headers, completely removing URL query-parameter fallbacks (`internal_token` and `reviewer_token`) to prevent credential leakage in logs and Referer headers.<br>Commit SHAs: ``f81d97897e342f81488517afbb5b83b6c03aa217``, ``e12d15be656d9fc7e4b61aaaebcef0a9bf9e2311`` |
| **Finding #3** | 🟡 Medium | Cryptographic Key Reuse (JWT Secret for Document Signing) | **Resolved** | Replaced `JWTSecret` reuse in `storage.NewLocalStorage` with a dedicated, distinct `DOCUMENT_SIGNING_SECRET` environment variable and configuration field, enforcing cryptographic key separation between session JWTs and document viewing URLs.<br>Commit SHAs: ``f81d97897e342f81488517afbb5b83b6c03aa217``, ``e12d15be656d9fc7e4b61aaaebcef0a9bf9e2311`` |
| **Finding #4** | 🟢 Low | Storage Layer Error Detail Leakage in Reviewer Submissions | **Resolved** | Updated `GetPendingKYBKYESubmissions` in `auth-service` to log raw storage errors server-side via `log.Printf(...)` while appending generic error strings without string interpolation or internal storage path details to user-facing `sub.DocumentErrors`.<br>Commit SHAs: ``4e7be5d31378bffa2c23839577b715ac731abf04``, ``1aa0fa089380c528dfd75346d0268d8c785dd59f`` |
| **Finding #5** | 🔴 High | Unbounded Request Body Read in Profile Updates | **Resolved** | Wrapped `r.Body` with `http.MaxBytesReader(w, r.Body, 1<<20)` (1MB cap) in `UpdateProfile` (`auth-service`) prior to `io.ReadAll`, preventing memory exhaustion DoS attacks on profile updates.<br>Commit SHAs: ``4e550288e34562d4cea04940e0f65a1e1f1df280``, ``5acf22c84d21f228833d5e851c100c150cd9f94f`` |
| **Finding #6** | 🟢 Low | Raw Database Driver Error Disclosure on Username Conflict | **Resolved** | Added `mongo.IsDuplicateKeyError(err)` check on `UpdateUser` failure path in `UpdateProfile`, returning HTTP 409 Conflict with a clean message `{"error": "username is already taken"}` while logging raw MongoDB driver errors server-side only.<br>Commit SHAs: ``f15dadfa4c281607fb4ecafbdafb6bcf82263eb2``, ``7a4d409368d7e2096ed9a823ad162243f0a9c35e`` |
| **Finding #7** | 🟢 Low | Missing Phone Field Format and Length Validation | **Resolved** | Implemented E.164 phone regex validation (`^\+?[0-9]{7,15}$`) for `phone` profile updates in `UpdateProfile`, rejecting empty strings (`"phone": ""`) and malformed phone strings with HTTP 400 Bad Request.<br>Commit SHAs: ``f15dadfa4c281607fb4ecafbdafb6bcf82263eb2``, ``7a4d409368d7e2096ed9a823ad162243f0a9c35e`` |
| **Finding #8** | 🟡 Medium | Shared MongoDB Database Coupling Between Services | **Resolved** | Enforced database-per-service isolation by updating default configuration fallbacks to `auth_db` for `auth-service` and `user_db` for `user-service`. Restructured docker-compose and .env files to pass dedicated `AUTH_MONGO_DATABASE`, `USER_MONGO_DATABASE`, and `CHAT_MONGO_DATABASE` variables. Updated deployment docs documenting pre-production DB reset.<br>Commit SHAs: ``2553814de9be4162c34e367c3acb97eeb11c39e9``, ``be7beafa7c64dfce9f31e1b47a2a89602a7dbf30`` |
| **Finding #9** | 🟢 Low | Monorepo Shared Dependency Relative-Path Coupling | **Resolved (Architectural Decision)** | Resolved via documented architectural decision in `docs/REPOSITORY_MAP.md` §5 rather than a code change. Documented relative-path resolution (`replace github.com/project/shared/infra => ../../shared/infra`), service extraction rules (copy `shared/infra` alongside service), maintenance risk (manual re-sync required for copied instances), and long-term modularization trigger (publish versioned module if 3+ external apps depend on copied instances).<br>Commit SHAs: ``a35ca8670818a6d1c44b5bfd21ed211bd3f38c83``, ``82f0eec786935b5ee3051fba4379327eb8d06f74`` |
| **Finding #10** | 🟢 Low | Team-Scale Organizational Readiness Gaps | **Open — Not Yet Addressed (Deferred)** | **Deferred**: Governance and team-scale workflow controls remain open for future implementation *(Process item unrated in original report)*. Outstanding tasks include creating `CONTRIBUTING.md`, configuring `.github/CODEOWNERS`, verifying automated GitHub branch protection enforcement on `main`, and establishing a module-ownership map across microservices. |

---

## GetPendingKYBKYESubmissions Storage Error Detail Sanitization (Finding #4)

- **Implementation Detail**: Remediated internal storage error disclosure in `auth-service` (`GetPendingKYBKYESubmissions` in `services/auth-service/internal/handlers/auth.go`). Previously, signed URL generation failures for reviewer document previews appended `fmt.Sprintf("Failed to load <doc_type>: %v", err)` to the user-facing `DocumentErrors` response array, exposing internal storage paths and driver-level error details to reviewers. Updated `GetPendingKYBKYESubmissions` to log underlying storage errors server-side via `log.Printf(...)` while appending generic error strings without string interpolation (`"Failed to load id_front"`, `"Failed to load id_back"`, `"Failed to load selfie"`, and `"Failed to load business_proof"`). Updated regression test `TestGetPendingKYBKYESubmissions_StorageError` in `auth_test.go` and frontend mock tests to assert exact generic error strings and confirm no raw error details or colon interpolation are exposed.
- **Commit SHA**: ``4e7be5d31378bffa2c23839577b715ac731abf04``
- **Verification**: Verified via `TestGetPendingKYBKYESubmissions_StorageError` in `auth_test.go`, `flutter test` (126/126 pass), `go build ./...`, `go vet ./...`, and `go test ./services/auth-service/...`. ✅

## UpdateProfile Duplicate Username Error Sanitization & Phone Validation (Findings #6 & #7)

- **Implementation Detail**:
  1. **Finding #6**: Fixed raw database error disclosure in `auth-service` (`UpdateProfile` in `services/auth-service/internal/handlers/auth.go`). Previously, database update failures returned raw driver error text via `writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update user profile: " + err.Error()})`, leaking MongoDB collection and index schemas (`E11000 duplicate key error collection...`) on username conflicts. Added `mongo.IsDuplicateKeyError(err)` check on `a.store.UpdateUser` failure path, returning HTTP 409 Conflict with a clean message `{"error": "username is already taken"}` while logging raw errors server-side only.
  2. **Finding #7**: Added strict format and length validation for `phone` updates in `UpdateProfile`. Previously, `updateFields["phone"] = str` accepted arbitrary or empty strings, allowing accidental phone deletion via `"phone": ""`. Introduced E.164 phone regex validation (`^\+?[0-9]{7,15}$`) requiring 7 to 15 digits with optional leading `+`. Rejects empty strings (`"phone": ""`) and malformed phone strings with HTTP 400 Bad Request (`{"error": "phone number cannot be empty"}` / `{"error": "invalid phone number format"}`).
- **Commit SHA**: ``f15dadfa4c281607fb4ecafbdafb6bcf82263eb2``
- **Verification**: Verified via regression test subtests (`Duplicate Username Conflict Returns Clean 409 Without Raw Driver Text`, `Invalid Phone Format Rejected with 400`, and `Empty Phone String Rejected with 400` in `user_profile_test.go`), `go build ./...`, `go vet ./...`, and `go test ./services/auth-service/...`. ✅

## UpdateProfile Unbounded Request Body Cap (Finding #5)

- **Implementation Detail**: Remediated memory exhaustion vulnerability in `auth-service` (`UpdateProfile` in `services/auth-service/internal/handlers/auth.go`). Previously, `UpdateProfile` read the request body via `io.ReadAll(r.Body)` without a size boundary, allowing authenticated users to send arbitrarily large payloads and force full in-memory buffering before JSON decoding or IDOR validation. Wrapped `r.Body` with `http.MaxBytesReader(w, r.Body, 1<<20)` (1MB cap) prior to `io.ReadAll`. Added regression test `Request Body Exceeding 1MB Limit Rejected` in `user_profile_test.go` asserting that payloads exceeding 1MB return HTTP 400 Bad Request without application crashes or silent memory buffering.
- **Commit SHA**: ``4e550288e34562d4cea04940e0f65a1e1f1df280``
- **Verification**: Verified via `Request Body Exceeding 1MB Limit Rejected` in `user_profile_test.go`, `go build ./...`, `go vet ./...`, and `go test ./services/auth-service/...`. ✅

## Reviewer Auth Query-Param Fallback Removal & Document Signing Secret Separation (Findings #2 & #3)

- **Implementation Detail**:
  1. **Finding #2**: Hardened reviewer authentication in `auth-service` (`authenticateReviewer` in `services/auth-service/internal/handlers/auth.go`). Removed URL query-string fallbacks (`internal_token` and `reviewer_token`) which exposed long-lived credentials to HTTP access logs, browser histories, and `Referer` header leakage. `authenticateReviewer` now strictly requires `X-Internal-Token` and `X-Reviewer-Token` HTTP headers. Updated Flutter frontend (`api_client.dart` and `auth_provider.dart`) and mock tests to pass tokens exclusively in HTTP headers.
  2. **Finding #3**: Resolved key material reuse in `auth-service` (`cmd/main.go`). Previously, `storage.NewLocalStorage` reused `cfg.JWTSecret` for signing short-lived document viewing URLs, violating cryptographic key separation principles between session JWTs and document-view URLs. Introduced a dedicated required configuration field and environment variable `DOCUMENT_SIGNING_SECRET` in `config.go`, `infrastructure/.env.example`, `infrastructure/docker-compose.yml`, and `docs/DEPLOYMENT.md`. Updated `main.go` to pass `cfg.DocumentSigningSecret` to `storage.NewLocalStorage`.
- **Commit SHA**: ``f81d97897e342f81488517afbb5b83b6c03aa217``
- **Verification**: Verified via updated Go handler tests (`QueryParamInternalTokenRejected` and `QueryParamReviewerTokenRejected` in `auth_test.go`), Flutter tests (`flutter test` and `flutter analyze`), `go build ./...`, `go vet ./...`, and unit test suite execution. ✅

## KYB/KYE Review Approval Atomic Conditional Status Guard (Finding #1)

- **Implementation Detail**: Remediated race condition in `auth-service` (`ReviewKYBKYESubmissions` in `services/auth-service/internal/handlers/auth.go`). Previously, `ReviewKYBKYESubmissions` queried user status via `GetUserByID` and then updated the record unconditionally using `store.UpdateUser(ctx, userID, update)`. Concurrent review requests could both read `pending_approval`, pass status validation in memory, and both write, causing the last write to silently win and generating duplicate/contradictory audit log entries. Added `UpdateUserConditional` store method in `services/auth-service/internal/store/mongodb.go` which conditions `UpdateOne` on matching `_id` AND `kyc_status` (or `kye_status`) equal to `pending_approval`. Updated `ReviewKYBKYESubmissions` to execute `UpdateUserConditional`, returning HTTP 409 Conflict with `{"error": "submission status has already changed or been reviewed"}` when `MatchedCount == 0`.
- **Commit SHA**: ``bb1d0099a4e536686d0206d9d6e0a91453602147``
- **Verification**: Verified via regression test `TestReviewKYBKYESubmissions_ConcurrencyRace` in `auth_test.go` confirming 1 success (200 OK) and 1 conflict (409 Conflict) on concurrent reviews with exactly 1 audit log entry ("KYC_REVIEWED"), `go build ./...`, `go vet ./...`, and `go test ./...` in `auth-service`. ✅



## UpdateJobLocation Atomic Rate-Limit Throttle Reservation

- **Implementation Detail**: Resolved TOCTOU (time-of-check-to-time-of-use) race condition in `user-service` (`UpdateJobLocation` in `services/user-service/internal/handlers/handlers.go`). Previously, rate limiting/throttling checks were performed after database reads (`GetJob`) and subscription tier checks (`requireTier`), allowing two simultaneous requests to pass validation before either committed its in-flight lock or updated timestamp. Created `tryReserveLocationThrottleInMemory` helper for atomic in-memory reservation and moved the throttle reservation check to the immediate entry point of `UpdateJobLocation` (before DB queries or external calls). Ensured atomic in-flight reservation across both Redis (`checkLocationThrottleScript`) and in-memory modes. If any subsequent validation step fails, `clearInFlight()` is called to release the reservation.
- **Architecture & Dual-Path Verification**: Confirmed via `git show 118c40d -- services/user-service/internal/handlers/handlers.go` and `services/user-service/cmd/main.go:59` that the production Redis path (`if u.rdb != nil`) remains 100% intact and active for all deployments. In `cmd/main.go`, `ratelimit.NewRedisClient` enforces non-nil `redisClient` at startup. The Redis path executes `u.rdb.Eval(evalCtx, checkLocationThrottleScript, ...)` where Redis guarantees single-threaded atomic execution of the Lua script (checking `loc:inflight` and `loc:lastupdate` and setting `loc:inflight` in one round-trip). The in-memory map path (`tryReserveLocationThrottleInMemory`) is strictly an isolated fallback for unit tests where `u.rdb == nil` (e.g. `handlers_test.go:5156`). Moving reservation to the handler entry point (line 1834) before `GetJob` (line 1898) and `requireTier` (line 1916) closes the TOCTOU window. If any subsequent check fails (unauthorized, invalid coordinates, job missing, forbidden, job inactive, or upgrade required), `clearInFlight()` is called to delete `loc:inflight` and prevent deadlocking future updates for that job.
- **Commit SHA**: ``118c40d47a231a558201069bb485f271ab697b4e``
- **Verification**: Verified via `go test ./services/user-service/internal/handlers/... -run TestUserServiceHandlers/UpdateJobLocation_Throttle_Concurrent_Race_Handling -count=20 -race` passing 20 consecutive iterations with the `-race` detector enabled, `go test ./...` across all services, and `make ci`. ✅

## API Gateway Trusted-Proxy-Aware Client IP Resolution

- **Implementation Detail**: Resolved production issue where `api-gateway`'s reverse proxy (`services/api-gateway/internal/proxy/proxy.go`) unconditionally overwrote `X-Forwarded-For` with `req.RemoteAddr`, causing Caddy loopback connections (`127.0.0.1`) to collapse all client IPs to `127.0.0.1` and triggering false rate-limiting lockouts across unrelated users. Created `iputil` package (`services/api-gateway/internal/iputil/iputil.go`) providing `ExtractIP`, `IsTrustedProxy`, and `ResolveClientIP`. Configured `TRUSTED_PROXY_IPS` in `config.go` (defaulting to `127.0.0.1,::1`, configurable via environment variable to support CIDRs like `172.16.0.0/12`). Updated reverse proxy Director and `middleware.RateLimit` (`services/api-gateway/internal/middleware/limiter.go`) to check whether immediate connection IP (`req.RemoteAddr`) matches `TRUSTED_PROXY_IPS`. For trusted proxies with existing `X-Forwarded-For` headers, the real client IP at the head of the chain is preserved and forwarded downstream. Direct untrusted connections overwrite `X-Forwarded-For` with `req.RemoteAddr` to harden against client IP spoofing attacks. Documented trust chain Hop 1 (Caddy → api-gateway) and Hop 2 (api-gateway → auth-service) in code comments and updated `docs/DEPLOYMENT.md` Step 8.1.
- **Commit SHA**: ``4d2fda7ac63665ec4d9e050f594978118b4a7c79``
- **Verification**: Verified via unit test suite (`go test -v ./services/api-gateway/...` passing 100% including trusted proxy forwarding, untrusted spoofing overwrite, and empty XFF fallback), `go test ./...` across all services, live production VM deployment (`saas-core-deploy` run `30695839438`), live Caddy proxy requests (`https://api.logiclinkeg.tech`), direct `api-gateway` port 8080 spoofing checks, and pre-push hook validation (`.githooks/pre-push` gate exit code 0). ✅

## Cumulative Route Speed Check (ADR-0007 Phase 0)

- **Implementation Detail**: Added a cumulative route speed check in `user-service` (`UpdateJobLocation` in `services/user-service/internal/handlers/handlers.go`). Evaluates average velocity across the full route of validated waypoints (`Job.Waypoints` persisted via `$push` in `UpdateJobLocation` in `services/user-service/internal/store/mongodb.go`). If average speed from `CreatedAt` exceeds `MaxReasonableSpeedKmh` (150 km/h), the update is rejected with `implausible_speed` and `IMPLAUSIBLE_SPEED_DETECTED` security event shipping. Added regression test suite `TestUpdateJobLocation_SpeedCheck_CumulativeAndStep`.
- **Commit SHA**: ``12dd2f39b9c5e1293fa1a2f63e12c37a71fa015e``
- **Verification**: Verified via unit tests (`TestUpdateJobLocation_SpeedCheck_CumulativeAndStep`) and `make docs-check`. ✅

## Delivery and Shipping GPS Trail Settlement Reconciliation (ADR-0007 Phase 1)

- **Implementation Detail**: Implemented ADR-0007 Phase 1 actual distance settlement and under-distance manual review flagging in `user-service` (`CompleteJob` in `services/user-service/internal/handlers/handlers.go`). For delivery and shipping category services, `CompleteJob` calculates `ActualDistance` from the cumulative Haversine distance across recorded `Job.Waypoints`. If `ActualDistance < 0.70 * BookedDistance`, completion is halted and the job transitions to `models.JobStatusEscrowReconciliationRequired` with note `"tracked_distance_mismatch: actual X km vs booked Y km"`. Otherwise, employee payout uses the guaranteed floor `max(LockedEscrowAmount, A_actual)`. For non-COD escrow jobs, payouts exceeding `LockedEscrowAmount` are capped at `LockedEscrowAmount` per ADR-0002 to preserve wallet isolation and emit `ESCROW_LIMIT_EXCEEDED` audit logs. Added test suite `TestCompleteJob_ADR0007_Phase1_SettlementAndReconciliation`.
- **Commit SHA**: ``44e51b2efdc925c6862df04658b73429a9680154``
- **Verification**: Verified via `go vet`, `go test ./... -count=1` (`TestCompleteJob_ADR0007_Phase1_SettlementAndReconciliation`), and `make docs-check`. ✅



## Bcrypt Password Hashing

- **Implementation Detail**: Replaced plaintext comparison in auth-service with bcrypt password hashing.
- **Commit SHA**: ``48ece45eb6b0282194c2f7026a7a85c8fbd79917``
- **Verification**: Verified in `auth-service/internal/handlers/auth.go`. ✅

## Dual-Key rate limiting & lockouts

- **Implementation Detail**: Enforced lockout limits in `auth-service` on client IP and email with exponential backoff.
- **Commit SHA**: ``04185514a931e597de3e97da46b6842a691090db``
- **Verification**: Verified in `auth-service/internal/handlers/limiter.go`. ✅

## OTP TTL Expiry & Cleanup

- **Implementation Detail**: Added a 5-minute TTL to OTPs and a background database sweep sweeping expired OTPs every minute.
- **Commit SHA**: ``f3f313b97c034a4118aba1760403bf1a47911df1``
- **Verification**: Verified in `auth-service/internal/store/mongodb.go`. ✅

## Owner KYC Status Checks

- **Implementation Detail**: Restricts service creation, deposits, and job tracking to owners with approved KYC status.
- **Commit SHA**: ``49d453c92742deb58bf31e806da7f2a084ea1be2``
- **Verification**: Verified in `user-service/internal/handlers/handlers.go`. ✅

## JSON Injection Fix in WebSocket

- **Implementation Detail**: Replaced manual string concatenation in chat broadcast with `json.Marshal`.
- **Commit SHA**: ``d8e9f762fb9d3dff1e054285ef6e9c0954f35e4a``
- **Verification**: Verified in `chat-service/internal/chat/hub.go`. ✅

## WebSocket Channel Authorization

- **Implementation Detail**: Restricts channel subscriptions to job participants (Owner or Employee) by querying user-service.
- **Commit SHA**: ``54750d0711e56a2afc48508aed44c2515ac39433``
- **Verification**: Verified in `chat-service/internal/handlers/chat.go`. ✅

## SSE Stream Authentication

- **Implementation Detail**: Enforces SSE connection token verification by querying auth-service.
- **Commit SHA**: ``5dd15e27c7cc6f216b15e907e0eb2c1cbb26cde9``
- **Verification**: Verified in `notification-service/internal/handlers/handlers.go`. ✅

## CORS Origins Restriction

- **Implementation Detail**: Restricted notification SSE stream CORS from wildcard `*` to configured `ALLOWED_ORIGIN`.
- **Commit SHA**: ``49752a64c4a641153087c7e95958d37e33f3bc05``
- **Verification**: Verified in `notification-service/internal/handlers/handlers.go`. ✅

## X-Forwarded-For Spoof Hardening

- **Implementation Detail**: Edge api-gateway overwrites X-Forwarded-For. Gateway limiter keys off `RemoteAddr` directly.
- **Commit SHA**: ``aebb580fb7b5a9c7520034e865153fc08681cfb5``
- **Verification**: Verified in `api-gateway/internal/middleware/limiter.go` and `proxy.go`. ✅

## Tenant Subscription Gating

- **Implementation Detail**: POST /users/subscription upgrades require requester_id == tenant_id, auth-service check, and maps paid to pending_payment (requires manual activation).
- **Commit SHA**: ``1660178fa2bf2aa37535de5597ce92594ff8f61b``
- **Verification**: Verified in `user-service/internal/handlers/handlers.go`. ✅

## WebSocket Message Authorization

- **Implementation Detail**: Gated chat message broadcasts by canAccessChannel in WebSocket readPump.
- **Commit SHA**: ``1660178fa2bf2aa37535de5597ce92594ff8f61b``
- **Verification**: Verified in `chat-service/internal/handlers/chat.go`. ✅

## Cryptographically Signed JWTs

- **Implementation Detail**: Replaced raw user ID tokens with signed HS256 JWT tokens containing user ID, role, tenant ID, and email. Added POST /auth/refresh to reissue tokens. Downstream services validate JWT signatures and expiry locally.
- **Commit SHA**: ``4094f5a5746611d4103fb58943f851fad108f74d``
- **Verification**: Verified in `auth-service`, `chat-service`, `notification-service`, `user-service`. ✅

## auth-service XFF Trust Boundary Hardening

- **Implementation Detail**: auth-service rate limiter only trusts XFF headers if verified by the dynamic GATEWAY_SECRET header injected by the API Gateway.
- **Commit SHA**: ``d2638b2bda8d6e25bc1d5013c91511814f55a6f4``
- **Verification**: Verified in `auth-service` getClientIP. ✅

## Signup-time Anti-spam OTP

- **Implementation Detail**: Gated signup with OTP confirmation. Accounts are created as unconfirmed (is_confirmed = false) and login is rejected until the signup OTP is verified.
- **Commit SHA**: ``eecd7e9114107c88b9005be1c4870fba2331e3df``
- **Verification**: Verified in `auth-service` Signup, Login, and VerifyOTP. ✅

## JWT Secret Hardening

- **Implementation Detail**: Removed hardcoded JWT secret fallback in all 4 services. Services now require JWT_SECRET env var on startup and fail-fast if it's missing.
- **Commit SHA**: ``b4bb3e57aa776386040fa635aaf3990c405e6dff``
- **Verification**: Verified via startup crash test. ✅

## Gateway Secret Hardening

- **Implementation Detail**: Removed hardcoded X-Gateway-Secret. Both api-gateway and auth-service now require the GATEWAY_SECRET env var on startup and fail-fast if it's missing.
- **Commit SHA**: ``85ee9eaf8114096aef85eb77fd2d84291218a908``
- **Verification**: Verified via startup crash test. ✅

## Job Endpoint Access Control

- **Implementation Detail**: Secured GET /users/jobs/get?id= by strictly restricting access to matching owners/employees (validated via JWT) or trusted internal clients via X-Internal-Token header. Closed resolveToken() unverified bypass.
- **Commit SHA**: ``5c728683518528cfa3197b0f6a4175fb12fe2e1a``
- **Verification**: Verified via user-service integration test and cURL validation. ✅

## Employee Toggle Authentication

- **Implementation Detail**: Fixed POST /auth/employee/toggle security gap by requiring the owner's password and verifying it with bcrypt before freezing or activating employees.
- **Commit SHA**: ``d43021c052600158902c3a2ac2190d8b94888833``
- **Verification**: Verified via auth-service compilation. ✅

## Audit Log Access Control

- **Implementation Detail**: Secured GET /auth/audit-log by strictly requiring requester_id query param and restricting access to matching tenant owner (validated via JWT). Closed unverified bypass.
- **Commit SHA**: ``58436e3032a0e8ff78034036e723f64846d242d9``
- **Verification**: Verified via auth-service unit test and cURL validation. ✅

## GetUser Endpoint Access Control

- **Implementation Detail**: Secured GET /auth/user by requiring `X-Internal-Token` for internal service-to-service calls (chat/notification/user-service) and valid signed JWT for external callers. Removed raw-ID passthrough. Updated all 4 internal callers to inject `X-Internal-Token` header. Added `INTERNAL_SERVICE_TOKEN` fail-fast to notification-service.
- **Commit SHA**: ``b6d4f47b649614e491a8b6aa62e5c2abfb4a770e``
- **Verification**: Verified via compilation and existing test suites (all pass). ✅

## Hardcoded Secrets Audit

- **Implementation Detail**: Audited entire codebase for hardcoded secrets. Removed JWT fallbacks, X-Gateway-Secret, and confirmed via repo-wide regex audit that no other secrets exist.
- **Commit SHA**: ``fbdbb314d685f5bb6946b53351bc36d302dfce54``
- **Verification**: Verified via repo-wide regex audit. ✅

## Gateway Internal Token Stripping

- **Implementation Detail**: Edge api-gateway removes any client-supplied `X-Internal-Token` before proxying requests to backends.
- **Commit SHA**: ``b1fa777a6291679b651690157cacd676229b1a1b``
- **Verification**: Verified in api-gateway proxy.go. ✅

## CompleteJob Authorization Check

- **Implementation Detail**: Enforced user/employee role identity and internal X-Internal-Token verification on CompleteJob.
- **Commit SHA**: ``3b394868e87932633dc4a87233a4883b0f35b377``
- **Verification**: Verified via user-service unit tests. ✅

## Notification Auth Enforcement

- **Implementation Detail**: Enforced X-Internal-Token authentication on Send and BroadcastJobAlert endpoints in notification-service.
- **Commit SHA**: ``298f92ad476983313f665111c07d0dd70689af06``
- **Verification**: Verified via notification-service unit tests. ✅

## GetHistory Channel-Access Check

- **Implementation Detail**: Enforced requester_id (JWT token) and channel access (canAccessChannel) validation on GetHistory in chat-service.
- **Commit SHA**: ``9ffd4eec768ba1903ea1339780ab2038bc0ed8d5``
- **Verification**: Verified via chat-service unit tests. ✅

## Employee Toggle Lockout

- **Implementation Detail**: Enforced limiter lockout and failure recording on failed owner password check in ToggleEmployee.
- **Commit SHA**: ``ebe5f62e41459ede18a1a9a4644d9e99cb5574cd``
- **Verification**: Verified via compilation and logic flow analysis. ✅

## Token Refresh 7-Day Limit

- **Implementation Detail**: Gated token refresh to reject tokens that expired more than 7 days ago.
- **Commit SHA**: ``ebe5f62e41459ede18a1a9a4644d9e99cb5574cd``
- **Verification**: Verified via compilation and logic flow analysis. ✅

## ID and OTP Cryptographic Hardening

- **Implementation Detail**: Removed weak fallbacks from generateID and generate4DigitOTP, causing fail-fast logs on failure.
- **Commit SHA**: ``ebe5f62e41459ede18a1a9a4644d9e99cb5574cd``
- **Verification**: Verified via compilation. ✅

## WebSocket Origin Verification

- **Implementation Detail**: Restricted WebSocket connection origins to match configured ALLOWED_ORIGIN in chat-service.
- **Commit SHA**: ``a55af8d29f7860a9bf8629d8448855f616f393cb``
- **Verification**: Verified via compilation and test suites. ✅

## Membership Tier Enforcement

- **Implementation Detail**: Gated UpdateJobLocation location tracking endpoint behind PlanPaid check on Job Owner.
- **Commit SHA**: ``bff88aabb27c72887ccb2976adc95e97e9b37e75``
- **Verification**: Verified via unit and integration tests. ✅

## CloudWatch Security Log Shipping

- **Implementation Detail**: Structured JSON log event to CloudWatch Logs for security-relevant blocked events in auth, user, and chat services.
- **Commit SHA**: ``cc903dd325c89423f15d820f3a801f2dcfb734cf``
- **Verification**: Verified via unit, race, and log shipping tests. ✅

## mTLS Stage 1: Dev CA & Certs

- **Implementation Detail**: Created generate-certs.sh script generating Root CA and leaf certificates for local dev.
- **Commit SHA**: ``bbab3a657d00cea1309b2a17a5a01e0a01d8f88b``
- **Verification**: Verified via cert creation and gitignore validation. ✅

## mTLS Stage 2: TLS Server Config

- **Implementation Detail**: Configured auth, chat, notification, and user services to serve HTTPS with client cert verification (tls.RequireAndVerifyClientCert).
- **Commit SHA**: ``28a31dcd94db5d0c5ade855c5f8949f00daa97cd``
- **Verification**: Verified via compilation and test execution. ✅

## mTLS Stage 3: TLS Client Config

- **Implementation Detail**: Updated internal HTTP clients in api-gateway, chat, notification, and user services to use custom TLS client configuration with hostname verification and local root CA trust.
- **Commit SHA**: ``45fffa12de3c33fa7e668540c0136d6a205ea521``
- **Verification**: Verified via compilation and test execution. ✅

## mTLS Stage 4: Docker & Env Wiring

- **Implementation Detail**: Configured docker-compose.yml to mount local certs and keys, updated service URLs to HTTPS, and updated env templates.
- **Commit SHA**: ``dff2df441e5fc3c7e6ffaeadae2a69bac48ea919``
- **Verification**: Verified via configuration review. ✅

## mTLS Stage 5: Verification

- **Implementation Detail**: Created and ran an integration test (mtls_integration_test.go) verifying handshake rejection of missing/untrusted client certs and success of trusted ones.
- **Commit SHA**: ``558749397dd8c4ea956a4ef7c1cd95126cc372eb``
- **Verification**: Verified via integration tests. ✅

## Redis Rate Limiting Stage 5: Failure Mode

- **Implementation Detail**: Implemented fail-closed behaviors for Redis runtime unavailability, with audit logging and rate restriction.
- **Commit SHA**: ``2914dc8fb9c6c34c4edc644ce7ff2031fc5b5b54``
- **Verification**: Verified via compilation and code review. ✅

## Prevent Duplicate Ratings

- **Implementation Detail**: Added compound unique index on ratings for (job_id, rated_by) and returned 409 Conflict when duplicate rating is submitted (identified during schema review).
- **Commit SHA**: ``c0564c0fbd217a1d8de9501335bef4ec796a7e31``
- **Verification**: Verified via integration tests. ✅

## Complaint Routing Stage 2: Atomic Agent Assignment

- **Implementation Detail**: Implemented atomic support agent assignment using MongoDB FindOneAndUpdate to prevent race conditions on concurrent ticket creation.
- **Commit SHA**: ``1f46ed23763eca30135f43afdd0f52589174ec0f``
- **Verification**: Verified via compilation. ✅

## External HTTPS Listener on api-gateway

- **Implementation Detail**: Migrated the gateway's external port to listen on HTTPS with separate EXTERNAL_TLS credentials, keeping public and internal mTLS domains distinct.
- **Commit SHA**: ``da7960a66651c5005761807cd8096da40d5ff6eb``
- **Verification**: Verified via compilation and configuration. ✅

## SimulateEmployeeAction Authorization

- **Implementation Detail**: Enforced JWT authentication on simulate employee action endpoint, validating that the token matches the requested employee email.
- **Commit SHA**: ``0a2cdb45d6ec0fef649f55b716ac7b5a89089a73``
- **Verification**: Verified via unit test. ✅

## Mask plain text tokens in logs

- **Implementation Detail**: Replaced raw JWT / session tokens with authenticated IDs (userID / tenantID) in stdout logs to prevent credential leakage.
- **Commit SHA**: ``6c5675bcdd79b002cea675500671078e92810aa6``
- **Verification**: Verified via grep checks. ✅

## Gateway Info & Health Leak Fix

- **Implementation Detail**: Stripped routes/topology leakage from public / endpoint and reduced public /health endpoint to basic status, moving detailed metrics to authenticated /health/internal.
- **Commit SHA**: ``3fd832aa4d661279626bc6a521b9b3b7b1d21d8e``
- **Verification**: Verified via compilation and route checks. ✅

## Constant-time internal token compare

- **Implementation Detail**: Replaced standard string comparison operators with subtle.ConstantTimeCompare in all X-Internal-Token verification checks to mitigate timing attacks.
- **Commit SHA**: ``6698e3b29a27c0a7c2411fce02e9fa0fded9479c``
- **Verification**: Verified via test execution. ✅

## Reviewer Identity Gap Fix

- **Implementation Detail**: Added reviewer token auth to pending, review, and view doc endpoints, populated ReviewerID on review, and logged reviewer ID in security logs.
- **Commit SHA**: ``98533e7ae7b300f302d75d512b770128757a1582``
- **Verification**: Verified via auth-service integration tests. ✅

## Mask Plaintext OTP Codes in logs

- **Implementation Detail**: Restricted logging of plaintext OTP code values during signup and login 2FA in `services/auth-service/internal/handlers/auth.go#L229` and `services/auth-service/internal/handlers/auth.go#L371` to local environments only (`isLocal == true`).
- **Commit SHA**: ``9d7fa3bde676d280cd89cdd10106a75b51d81b37``
- **Verification**: Verified via auth-service integration/unit tests. ✅

## Gated Wallet Deposit Endpoint

- **Implementation Detail**: Gated the public `/users/wallet/deposit` endpoint behind a strict environment allow-list (`"local"` and `"test"` only). Refactored user-service configuration to read `APP_ENV` from config rather than inline, and added verification tests for both production and unset/empty environment configurations to ensure unverified deposits are securely blocked.
- **Commit SHA**: ``2fc19e412253afda248acab62720bdaa2bbe9da4``
- **Verification**: Verified via unit tests. ✅

## Owner-Authenticated Employee Provisioning

- **Implementation Detail**: Enforced owner authentication on the employee signup endpoint (`POST /auth/signup` when `role=employee`), requiring a valid JWT matching the requested `owner_id` with role `owner`. Added rate limiting and audit logging via `UNAUTHORIZED_EMPLOYEE_PROVISION_BLOCKED` security events. Documented in [ADR-0001](../adr/0001-owner-authenticated-employee-provisioning.md).
- **Commit SHA**: ``a6eef07e86b8ed57ad9d5e0fcdcb70f9fd832fe5``
- **Verification**: Verified via auth-service integration tests. ✅

## Per-Job Escrow Isolation, Zero-Value Fail-Closed & Concurrency Hardening

- **Implementation Detail**: Reverted unsafe GPS coordinates in price recalculations; persisted LockedEscrowAmount at booking; implemented atomic per-job escrow isolation in MongoDB with sequential dev fallbacks; capped payouts/refunds at the locked ceiling; added dynamic context-cancellation rollback and record deletion on TrackJob persistence failures; failed-closed with `escrow_amount_unrecorded` error if LockedEscrowAmount is zero; verified race-condition closure (CompleteJob vs CancelJob concurrency) through multi-goroutine tests. Documented in [ADR-0002](../adr/0002-per-job-escrow-integrity.md).
- **Commit SHA**: ``c78590dbcac14cfd11397ebe8dc47ac540c8a9ed``
- **Verification**: Verified via user-service integration and concurrency tests. ✅

## TrackJob Non-COD Payment APP_ENV Gate

- **Implementation Detail**: Restricts `TrackJob` to accept non-COD payment methods (such as `wallet` or bank cards) ONLY when `APP_ENV` is explicitly set to `"local"` or `"test"`. All other environments (including production and unset/empty configurations) continue to reject non-COD payments at the endpoint level to prevent un-auditable fund flows. This exception allows end-to-end integration and concurrency testing of the escrow paths.
- **Commit SHA**: ``ac569b962fe12c61e471744c6cfaf536b5b7ce36``
- **Verification**: Verified via user-service integration test suite (checking both rejection in production-like configs and bypass success in test config). ✅

## COD Completion Concurrency Hardening

- **Implementation Detail**: Hardened the Cash on Delivery (COD) job completion path to be atomic by updating the job document status from `active` to `completed` inside the completion transaction (using conditional `UpdateOne`). If the job status is already updated, subsequent concurrent completion attempts will fail to match the query and are rejected with a 409 Conflict. This prevents duplicate completions and duplicate ledger entries.
- **Commit SHA**: ``2c914b98d29631938e543bb770046666180a84b8``
- **Verification**: Verified via user-service concurrency tests. ✅

## OTP AES Key Fail-Closed Hardening

- **Implementation Detail**: Hardened `otpcrypto.NewCipher` to accept the current environment (`AppEnv`). In non-local and non-test environments, it now strictly requires `OTP_AES_KEY` to be set, to be a valid hex string, and to be exactly 32 bytes (after hex decoding), failing startup immediately with a panic/fatal log on any invalid key configuration rather than using the insecure ephemeral fallback or silent padding.
- **Commit SHA**: ``a2e1cffeda51294619c3d58426e77d498c3900ce``
- **Verification**: Verified via otpcrypto unit tests (`TestNewCipher_Validation`). ✅

## Employee Job Assignment Tenant Isolation Gating

- **Implementation Detail**: Gated job assignment in `TrackJob` to verify that the assigned employee actually belongs to the calling owner's tenant and has an active employee role. Refactored user-service's internal `isEmployeeActive` helper to `verifyEmployeeAssignment` to query auth-service and validate both `role == "employee"`, matching `tenant_id`, and `is_active == true` before allowing assignment. Documented in [ADR-0003](../adr/0003-employee-assignment-tenant-binding-check.md).
- **Commit SHA**: ``2c914b98d29631938e543bb770046666180a84b8``
- **Verification**: Verified via user-service integration test suite (`TrackJob Employee Assignment Gating`). ✅

## Geographic Coordinate Bounds Validation

- **Implementation Detail**: Enforced strict geographic coordinate bounds validation (latitude: -90 to 90, longitude: -180 to 180) in `TrackJob` and `UpdateJobLocation` inside `user-service`. Validates inputs at the handler level, rejecting invalid requests with 400 Bad Request (`invalid_coordinates`). For `UpdateJobLocation`, it generates a `[SECURITY WARNING]` and ships a security event `INVALID_COORDINATES_DETECTED` prior to checking other constraints.
- **Commit SHA**: ``f95367ee3f2cc95be594c795037c874d219269b9``
- **Verification**: Verified via user-service integration test suite (`TestUserServiceHandlers/Geographic_Coordinate_Bounds_Validation`). ✅

## Default APP_ENV Fail-Open Default Hardening

- **Implementation Detail**: Changed default `APP_ENV` fallback value from `local` to `production` when unset in `auth-service` and `user-service`. This ensures the application runs in the most restrictive mode (disabling dev OTP leak, enforcing mTLS, restricting payment methods, etc.) unless `APP_ENV` is explicitly set to `local` or `test`.
- **Commit SHA**: ``ba29c790c0eff5ecb758ff333b3c87d11d396d63``
- **Verification**: Verified via `services/auth-service/internal/config/config_test.go` and `services/user-service` suite. ✅

## Redis-Backed JWT Revocation Denylist & Logout Endpoint

- **Implementation Detail**: Added a cryptographically secure random UUID `ID` (`jti`) to all issued JWT claims. Integrated a Redis-backed denylist in `jwtutil.ValidateToken` that checks the JTI and fails-closed (rejects authentication and logs `[SECURITY CRITICAL]` security alerts) if Redis is unreachable. Added `jwtutil.RevokeToken` which sets the JTI in Redis with a TTL covering the remaining validity plus the 7-day refresh window to prevent session refresh abuse. Exposed `POST /auth/logout` endpoint in `auth-service` to revoke the caller's JWT.
- **Commit SHA**: ``9a534b461e9993cf27fc261a6723b6bc5aca866c``
- **Verification**: Verified via `services/auth-service/internal/handlers/auth_test.go` (`TestLogout_Denylist`). ✅

## Constant-Time Comparison in VerifyOTP

- **Implementation Detail**: Replaced direct string comparison of the decrypted OTP code with `subtle.ConstantTimeCompare` in `services/auth-service/internal/store/mongodb.go` to prevent timing side-channel attacks on OTP validation.
- **Commit SHA**: ``b798510b7350d1c0296cd753ab7094ab941b7610``
- **Verification**: Verified via auth-service integration tests. ✅

## 6-Digit OTP Entropy Hardening

- **Implementation Detail**: Increased OTP code length from 4 digits to 6 digits by updating `generate4DigitOTP` to `generate6DigitOTP` (generating a cryptographically random number in the `[0, 999999]` range and formatting with `%06d`), significantly increasing the keyspace.
- **Commit SHA**: ``6aa28cd9be19478fb813876c181896d678762335``
- **Verification**: Verified via auth-service integration tests. ✅

## Chat History Query Limit Hardening

- **Implementation Detail**: Enforced a hard upper bound of 500 on the `limit` query parameter for the `/chat/history` endpoint in `services/chat-service/internal/handlers/chat.go` to prevent potential Denial of Service (DoS) and out-of-memory issues from requesting unboundedly large history sets.
- **Commit SHA**: ``ec1d3278365f6e0d0e9fc53397198d2af91f3fbf``
- **Verification**: Verified via chat-service integration tests (`TestGetHistoryAccessControl/Limit_Clamping_Verification`). ✅

## Query-Param Tokens Accepted Tradeoff

- **Implementation Detail**: Documented transporting authentication tokens via query parameters for browser APIs that do not support custom headers (WebSockets, SSE, and ViewDocument short-lived URLs) as an accepted design tradeoff. Verified that the `api-gateway` access logs and error logs natively redact them by logging only the URL Path (`r.URL.Path`) rather than full request URLs.
- **Commit SHA**: ``2fcee8d14ed5aee74fe8441401ee496ce9720fcd``
- **Verification**: Verified by auditing `services/api-gateway/internal/middleware/logging.go` and `services/api-gateway/internal/proxy/proxy.go`. ✅

## Employee Toggle active enumeration hardening

- **Implementation Detail**: Collapsed specific owner-mismatch, non-employee, and not-found error returns inside the HTTP handler of `ToggleEmployee` into a generic `"employee not found or not authorized for this owner"` client-facing error message to prevent valid email enumeration by malicious owners, while retaining detailed backend logs.
- **Commit SHA**: ``0cd553d42f60ce8d03ed9f79651445602cfe981f``
- **Verification**: Verified via auth-service integration tests. ✅

## CI Pipeline Security Hardening & Flutter Validation

- **Implementation Detail**: Hardened the GitHub Actions CI pipeline by adding `govulncheck` vulnerability scanning and `gosec` static security analysis to the Go services build matrix, and integrated a Flutter job that runs `flutter analyze` and `flutter test` on the frontend workspace.
- **Commit SHA**: ``db5accacce8ece19091f83a54f5b43555e3ec6d8``
- **Verification**: Verified via pipeline configuration validation and syntax checking. ✅

## TrackJob Owner ID Spoofing & Regression Hardening

- **Implementation Detail**: Reverted the unsafe `owner_id` raw-ID fallback in `TrackJob` that allowed unverified raw hex string inputs. To address the customer-initiated booking flow where customers do not have access to the owner's JWT token, the handler now securely loads the service record from the database by its `service_id` and resolves the target `owner_id` server-side via `svc.TenantID`. If the client explicitly provides an `owner_id` (e.g. in owner-initiated flows), the backend strictly validates that it is a cryptographically verified JWT token and cross-checks that the resolved ID matches the service's `TenantID`, rejecting mismatch attempts with `403 Forbidden` and malformed values with `401 Unauthorized`. This prevents tenant bypass/IDOR and preserves existing owner-initiated flows.
- **Commit SHA**: ``651f9c025ce5244a364f6988293517c9951bfd46``
- **Verification**: Verified via `services/user-service/internal/handlers/handlers_test.go` (`TestUserServiceHandlers/TrackJob_Security_-_Owner_ID_server-side_resolution`). ✅

## TrackJob Customer Booking Employee Pre-Assignment Gating Correctness

- **Implementation Detail**: Corrected the execution order in the `TrackJob` handler to ensure that the owner ID is fully resolved (either decoded from the owner JWT or resolved server-side from `svc.TenantID` via database service lookup) before calling `verifyEmployeeAssignment`. This resolves a regression where customer-initiated bookings with employee pre-assignment failed because the assignment check was run with an empty owner ID.
- **Commit SHA**: ``bb405d3dea2c8f4464433e4635a7e4db563adc08``
- **Verification**: Verified via `services/user-service/internal/handlers/handlers_test.go` (`TestUserServiceHandlers/TrackJob_Customer-Initiated_Employee_Assignment_Gating`). ✅

## Handled Unchecked Response Writes in notification-service

- **Implementation Detail**: Captured and handled unchecked response writing and JSON encoding errors (gosec G104) across all handlers in `services/notification-service` to satisfy CWE-703 bounds. Implemented local helper functions, structured error handling to print log diagnostics on write failures, and added `ReadHeaderTimeout` to prevent Slowloris attacks. Resolved false positives via targeted inline `// #nosec` annotations.
- **Commit SHA**: ``4267ef27633bea94036287e535404174c92a92ce``
- **Verification**: Verified via local gosec analysis (`Issues: 0`) and microservice testing suite. ✅

## Codebase-wide G104 Unhandled Error Security Hardening
 
- **Implementation Detail**: Resolved 125 unhandled error warnings (gosec G104) across all Go microservices and shared libraries (`api-gateway`, `auth-service`, `chat-service`, `notification-service`, `user-service`, `shared/infra`). Consolidated response writing logic into a single shared helper package `shared/infra/handlerutil` (`WriteJSON` and `WriteBytes`), handled database transaction/connection cleanup errors, and configured local pre-push hook and CI checks to run G104 security scans codebase-wide.
- **Commit SHA**: ``123ffc76c66d7efce8653f99b709289418501392``
- **Verification**: Verified via local gosec analysis (`Issues: 0`) and microservice testing suite. ✅
 
## Codebase-wide Gosec Security Hardening and Full-Scope Verification
 
- **Implementation Detail**: Performed a full-scope unfiltered `gosec ./...` security audit across all 6 modules. Fixed Slowloris attack vectors (G112) by configuring `ReadHeaderTimeout: 3 * time.Second` on `http.Server` in `chat-service` and `user-service`. Mitigated local directory traversal vulnerabilities (G304) in `auth-service` document upload/open storage paths by introducing strict prefix path validation. Added explicit, justified `//nolint:gosec` exception annotations to handle false positives in G118 (WebSockets and async log shipping), G304/G703/G306 (documentation generation and local TLS file boots), G404 (non-cryptographic retry jitter), and G704/G706 (SSRF and sanitised log statements). Reverted CI config narrowing to enforce unfiltered, full-scope security scanning repository-wide.
- **Commit SHA**: ``fee8376f9171fe3c6031c89e72f4f8175f807646``
- **Verification**: Verified via local full-scope gosec checks (`Issues: 0` across all modules) and test suite execution. ✅

## Upgrade golang.org/x/crypto to v0.53.0 for Go 1.24 CI Compatibility and CVE Mitigation

- **Implementation Detail**: Upgraded `golang.org/x/crypto` from `v0.33.0` to `v0.53.0` across `auth-service`, `chat-service`, and `user-service`. Version `v0.53.0` is the highest release compatible with the Go 1.24 CI toolchain (since `v0.54.0` requires Go 1.25+) and resolves all known CVEs in `golang.org/x/crypto` (CVE-2025-22869, CVE-2025-47914, CVE-2025-58181).
- **Commit SHA**: ``60b23555eb268f51112fc13a9811386605d62626``
- **Verification**: Verified via `gofmt`, `go build ./...`, `go vet ./...`, `go test ./...`, and `govulncheck ./...` across all services. ✅

## Upgrade golang.org/x/crypto to v0.54.0 & Vulnerability Mitigation

- **Implementation Detail**: Upgraded `golang.org/x/crypto` from `v0.33.0` to `v0.54.0` across all backend Go modules (`auth-service`, `chat-service`, `notification-service`, `user-service`, `api-gateway`, `shared/infra`). This resolved 17 vulnerabilities present in older releases (leaving only the uncalled, unmaintained upstream `openpgp` finding).
- **Commit SHA**: ``5006ba499dd6545455af3b3bc5cd67f5f178ead5``
- **Verification**: Verified via `govulncheck ./...`, `go build ./...`, `go vet ./...`, and full test execution (`go test ./...`) across all backend modules. ✅

## CreateService Negative Pricing Validation

- **Implementation Detail**: Added validation in `services/user-service/internal/handlers/handlers.go` (`CreateService`) rejecting negative `TenantBasePrice` or `TenantPricePerKM` (`< 0`) with HTTP 400 (`invalid_pricing`), while permitting zero (`0.0`) for free listings/services per business requirements.
- **Commit SHA**: ``1cb62d2d9bb3101e1f714319fe4d1f68727dfee1``
## Explicit Tenant Scoping for Notification SSE Streams (Item #3)

- **Implementation Detail**: Enforced tenant scoping on notification SSE broadcasts unless explicitly flagged global via `n.Global = true` or `BroadcastGlobal()`, preventing empty `tenant_id` payloads from leaking cross-tenant.
- **Commit SHA**: ``cd39b4db8a567093d2f82ad443e5e54ffc142023``
- **Verification**: Verified via `go test ./services/notification-service/... -run TestSSEHub -v` (`TestSSEHub_BroadcastScopingAndFiltering`). ✅

## Enforce HTTPS Scheme on API Gateway Backend Routes under mTLS (Item #4)

- **Implementation Detail**: Updated API Gateway default backend target URLs from `http://` to `https://` and added startup validation rejecting non-HTTPS targets when client mTLS certificates are active.
- **Commit SHA**: ``f4887a45ae917adaa6f0c84f689bedc9d07977bf``
- **Verification**: Verified via `go test ./services/api-gateway/... -run TestLoad -v` (`TestLoad`). ✅

## Nil User Pointer Dereference Guard in VerifyOTP (Item #5)

- **Implementation Detail**: Added explicit `if user == nil` check in `VerifyOTP` handler returning `404 Not Found` cleanly if a user is deleted concurrently post-OTP verification.
- **Commit SHA**: ``62b343376260bb40371ea39b1d1dd34f2ce5c214``
- **Verification**: Verified via `go test ./services/auth-service/... -run TestAuthHandlers/VerifyOTP_Gaps -v` (`OTPUserDeletedClean404`). ✅

## Compensating Rollback Logic for Non-Transactional Escrow Fallback (Item #6)

- **Implementation Detail**: Added warning diagnostic log `[ESCROW] ⚠ non-transactional fallback in use` and step-by-step compensating rollback functions to revert job and wallet balance writes if secondary steps fail in non-transactional fallback mode.
- **Commit SHA**: ``397164d9b617a96bc48d0bb542df66e44dbc89c8``
- **Verification**: Verified via `go test ./services/user-service/... -run TestMongoDB_ReleaseEscrowFallbackCompensate -v`. ✅

## Token Cache TTL Reduction in chat-service (Item #7)

- **Implementation Detail**: Reduced chat-service `verifyToken` in-memory cache TTL from 60 seconds to 5 seconds to mitigate windows where deactivated/banned users could retain WebSocket access.
- **Commit SHA**: ``8fbbe25a9bfd92570e36322c7d569141fc480f6b``
- **Verification**: Verified via `go test ./services/chat-service/... -run TestVerifyToken -v`. ✅

## Collision-Resistant UUIDs for Chat Messages and Tickets (Item #8)

- **Implementation Detail**: Completed a two-part fix for chat service ID collision risks: ticket ID generation was updated to RFC 4122 v4 UUIDs via `jwtutil.GenerateUUID()`, and `PersistMessage` message `_id` generation was updated to `msg-<uuid>` format (replacing `time.Now().UnixNano()`). `readPump` was also updated to block live WS broadcasts if DB persistence fails.
- **Commit SHA**: ``3ee92f9861123c39255f5f55defb10c1581da2ea``
- **Verification**: Verified via `go test ./services/chat-service/... -run TestMongoDB_ConcurrentPersistMessageNoCollision -v` (asserting 500 concurrent messages receive unique RFC 4122 `msg-<uuid>` IDs). ✅

## TrackJob Escrow Rollback Failure Job Preservation (Item #1)

- **Implementation Detail**: Resolved deep-tester Item #1 (severity 7/10, priority 8/10). If `RollbackEscrow` fails during `TrackJob` escrow lock rollback (after `UpdateJobLockedEscrow` error), the job record is no longer deleted. Instead, the handler executes a single retry attempt and, if rollback still fails, marks the job in MongoDB with status `escrow_reconciliation_required` (`models.JobStatusEscrowReconciliationRequired`) along with durable failure context in `ReconciliationNote` and `EscrowFailureReason`. This preserves the stuck-funds job document for operator reconciliation without blocking HTTP client responses.
- **Commit SHA**: ``9b61b343e1f39ef8e8e57ce432542b2ad7fdc680``
- **Verification**: Verified via `go test ./services/user-service/... -run TestTrackJob_EscrowRollbackFailure_ReconciliationRequired -v` (asserting job survival, status change, failure notes, and 500 error response). ✅

## TrackJob Request Idempotency via Idempotency-Key Header (Item #2)

- **Implementation Detail**: Resolved deep-tester Item #2 (severity 6/10, priority 7/10). Added support for `Idempotency-Key` / `X-Idempotency-Key` headers and `idempotency_key` JSON field in `TrackJob`. `UserService` tracks request idempotency keys in a thread-safe map, returning the previously created job record (with HTTP 200 OK) on repeat requests rather than creating duplicate jobs or locking escrow twice.
- **Commit SHA**: ``0d8c4a7eac56c0b2d1623c1e06c28c2eebfd07be``
- **Verification**: Verified via `go test ./services/user-service/internal/handlers -run TestTrackJob_IdempotencyKey -v` (asserting initial 201 Created and subsequent 200 OK with identical job ID and single DB record). ✅

## Remediation: Redis-Backed TrackJob Request Idempotency & 24h TTL (Item #2 Remediation)

- **Implementation Detail**: Corrected an incomplete fix for Item #2 (original commit `0d8c4a7eac56c0b2d1623c1e06c28c2eebfd07be`), which relied on a single-instance in-memory `idempotencyJobs` map (`map[string]string`) with no TTL. Replaced the in-memory map with Redis-backed key storage (`idempotency:job:<key> -> job_id`) with 24-hour TTL (`24 * time.Hour`). Removed `idempotencyMu` and `idempotencyJobs` fields from `UserService` struct.
- **Commit SHA**: ``25d683cc39a59671c83e7c25277d8173bee5550f``
- **Verification**: Verified via `go test ./services/user-service/internal/handlers -run TestTrackJob_RedisBackedIdempotency_MultiInstanceAndTTL -v` (asserting cross-replica duplicate detection between independent `UserService` instances sharing Redis, and 24-hour TTL expiration key setting in miniredis). ✅

## Remediation: Explicit Token Role Enforcement in CreateService & TrackJob (Item #4 Remediation - Part 1)

- **Implementation Detail**: Corrected an incomplete fix for Item #4 (original commit `a81a75323978195cf3d22c40dbc2c9400adc89a7`), where `resolveToken(x)` had been defined as a no-op pass-through `resolveTokenWithRole(x)` with zero role filters. Replaced bare `resolveToken` calls in `CreateService` (`req.OwnerID`) and `TrackJob` (`req.OwnerID`, `req.UserID`, `req.EmployeeID`) with explicit role requirements (`"owner"`, `"user"`/`"customer"`, `"employee"`), returning HTTP 401 Unauthorized on role mismatch.
- **Commit SHA**: ``97a02c0dcf8220b86eec43daabe794d7aeda1460``
- **Verification**: Verified via `go test ./services/user-service/internal/handlers -run TestRoleEnforcement_CreateServiceAndTrackJob -v` (asserting 401 Unauthorized with role mismatch error for employee/owner token role violations). ✅

## Remediation: Explicit Token Role Enforcement in Job Lifecycle Handlers (Item #4 Remediation - Part 2)

- **Implementation Detail**: Extended Item #4 remediation (original commit `a81a75323978195cf3d22c40dbc2c9400adc89a7`). Replaced bare `resolveToken` calls in job lifecycle endpoints (`GetJob`, `CompleteJob`, `CancelJob`, `UpdateJobLocation`) with explicit `resolveTokenWithRole` checks, returning HTTP 401 Unauthorized on role mismatch.
- **Commit SHA**: ``5ff9c141a5395d0229bb11315ff7c15017f18bda``
- **Verification**: Verified via `go test ./services/user-service/internal/handlers -run TestRoleEnforcement_JobLifecycle -v` (asserting 401 Unauthorized with role mismatch error for unauthorized token roles). ✅

## Remediation: Explicit Token Role Enforcement in Wallet & Subscription Handlers (Item #4 Remediation - Part 3)

- **Implementation Detail**: Extended Item #4 remediation (original commit `a81a75323978195cf3d22c40dbc2c9400adc89a7`). Replaced bare `resolveToken` calls in financial and administrative endpoints (`GetWallet`, `WalletDeposit`, `GetSubscription`, `UpdateSubscription`) with explicit `resolveTokenWithRole(..., "owner")` checks, returning HTTP 401 Unauthorized on non-owner tokens.
- **Commit SHA**: ``c6da74b1db9263c3ae7c02fd6b0a815f91447b85``
- **Verification**: Verified via `go test ./services/user-service/internal/handlers -run TestRoleEnforcement_WalletAndSubscription -v` (asserting 401 Unauthorized with role mismatch error for employee/user token role violations). ✅

## Remediation: Explicit Token Role Enforcement in RateJob & GetRatings Handlers (Item #4 Remediation - Part 4)

- **Implementation Detail**: Completed Item #4 remediation across all remaining call sites (original commit `a81a75323978195cf3d22c40dbc2c9400adc89a7`). Replaced bare `resolveToken` calls in `RateJob` (`req.RatedBy`, `req.RatedUser`) and `GetRatings` (`targetUserID`) with explicit `resolveTokenWithRole` checks, completing 100% role enforcement across all 18 endpoint token resolution locations in `handlers.go`. Zero bare `resolveToken` calls remain without role validation.
- **Commit SHA**: ``45328ebbcf8eb4adcca143c6ed5101d0cfb97208``
- **Verification**: Verified via `go test ./services/user-service/internal/handlers -run TestRoleEnforcement_RateJobAndGetRatings -v` and grep-counting 0 remaining bare `resolveToken` calls in `handlers.go`. ✅

## Remediation: Removal of Dead resolveToken Function (Task 2)

- **Implementation Detail**: Following the complete migration of all 18 token resolution locations in `user-service` to `resolveTokenWithRole`, deleted the legacy `resolveToken` pass-through function from `services/user-service/internal/handlers/handlers.go`. Verified via grep search that zero references to `resolveToken` remain anywhere in the repository.
- **Commit SHA**: ``60e8939ace375df1240e08e35a7efeddd77630aa``
- **Verification**: Verified via `grep -rn "resolveToken(" services/` returning zero caller sites, and full `user-service` build, vet, and test suite passing. ✅

## Remediation: Centralized Friendly Error Messages Utility & Raw Error Leakage Prevention

- **Implementation Detail**: Created `frontend/lib/core/error_messages.dart` (`friendlyErrorMessage(Object? error)`) mapping `ApiClientException` status codes (400, 401, 403, 404, 409, 429, 5xx) to clear, user-facing English error messages without branching on backend raw error strings or leaking internal validation codes. Connectivity errors (`SocketException`, `TimeoutException`, etc.) map to a connection issue message, and unrecognized errors fall back safely. Replaced raw error string display (`e.toString().replaceFirst(...)` / `e.message`) across all frontend providers and screens while preserving developer debug logging via `debugPrint`. Added table-driven unit test suite in `frontend/test/error_messages_test.dart` asserting zero raw string or status code leaks.
- **Commit SHA**: ``fc4456efed1f6f86787943ad15133a7b9f0845e1``
- **Verification**: Verified via `dart format --set-exit-if-changed lib/`, `flutter analyze` (0 issues), and `flutter test` (all tests passed including 4 new friendly error mapping unit tests). ✅

## Negotiable Transport Pricing Atomic Compare-and-Swap TOCTOU Hardening (ADR-0009)

- **Implementation Detail**: Remediated TOCTOU race conditions in the negotiable transport pricing flow (`RespondPrice` and `ProposePrice` in `user-service`). Conditioned `UpdateJobAgreedPrice` and `UpdateJobCancellation` MongoDB updates on `status == AwaitingPriceResponse`, returning `job_state_changed` on zero matched documents. Conditioned `UpdateJobPriceProposal` updates on `status == AwaitingPriceResponse` and `proposed_price == nil` (or matching current proposal). If `RespondPrice` encounters `job_state_changed` post-escrow lock, it automatically executes compensating `performRollbackEscrow` to refund locked funds and returns `409 Conflict`. Added concurrent race test suites (`TestRespondPrice_ConcurrencyRace_DoubleEscrowPrevention` and `TestProposePrice_ConcurrencyRace_OverwrittenProposalPrevention`). Authored ADR-0009.
- **Commit SHA**: ``ffb75f989bd25ed0ac5bb54f46094a66ecad0080``
- **Verification**: Verified via `gofmt`, `go build ./...`, `go vet ./...`, and `go test ./...` in `user-service` (100% passing). ✅

## ADR-0009 Hardening: Job State Changed Escrow Lock Rollback Retry & Operator Reconciliation Fallback (Gap 3)

- **Implementation Detail**: Remediated a financial leakage risk in `RespondPrice` (`user-service`). When `UpdateJobAgreedPrice` returns `job_state_changed` post-escrow lock, if the initial `performRollbackEscrow` call fails, the handler now retries `performRollbackEscrow` once. If the retry also fails, the handler invokes `u.store.UpdateJobReconciliation` to mark the job as `models.JobStatusEscrowReconciliationRequired` with durable diagnostic details in `ReconciliationNote` and `EscrowFailureReason`, while still returning HTTP `409 Conflict` (`"error": "job_state_changed"`) to the client. Added unit test `TestRespondPrice_JobStateChanged_RollbackFailure_ReconciliationFallback` in `negotiation_concurrency_test.go`. Updated ADR-0009.
- **Commit SHA**: ``42e5843b3471bb272f1deef9846ad14b79414e35``
- **Verification**: Verified via `gofmt`, `go build ./...`, `go vet ./...`, and `go test ./...` in `user-service` (100% passing). ✅

## ListServices Spatial Coordinate Bounds Validation Hardening

- **Implementation Detail**: Resolved "Flagged for Next Pass" item 3 in `docs/audit/shared-module-review.md`. Added `isValidCoordinate(refLat, refLon)` bounds validation (`-90 <= lat <= 90`, `-180 <= lon <= 180`) to the `ListServices` handler in `user-service` when `near_by=true` or when explicit `lat`/`lon` query parameters are supplied. On out-of-range inputs, the handler logs a `[SECURITY WARNING]`, ships a `handlerutil.ShipSecurityEvent` (`INVALID_COORDINATES_DETECTED`), and returns HTTP `400 Bad Request` (`{"error": "invalid_coordinates"}`). Added 4 unit tests in `list_services_test.go`.
- **Commit SHA**: ``679667f9c994edd582d5c6d79226e78d1b277320``
- **Verification**: Verified via `gofmt`, `go build ./...`, `go vet ./...`, and `go test ./...` in `user-service` (100% passing). ✅

## Production Infrastructure & Database Authentication Hardening

- **Implementation Detail**: Remediated critical public database vulnerability where MongoDB (27017) and Redis (6380) had zero authentication and published open ports to `0.0.0.0` on host machines. Enforced MongoDB root credentials (`MONGO_INITDB_ROOT_USERNAME` / `MONGO_INITDB_ROOT_PASSWORD`) and Redis authentication (`REDIS_PASSWORD` / `--requirepass`). Updated all microservice `MONGO_URI` and `REDIS_URI` strings. Restricted host port bindings for `mongo` (`127.0.0.1:27017:27017`) and `redis` (`127.0.0.1:6380:6379`) to localhost, preventing public internet database access while preserving inter-service communication across internal Docker bridge `saas-net`. Audited environment secrets in `infrastructure/.env.example`. Authored `docs/DEPLOYMENT.md` for generic Docker cloud VPS deployment.
- **Commit SHA**: ``49572882a98844de0f688fa97275c9a835dc93ce``
- **Verification**: Verified via `docker compose -f infrastructure/docker-compose.yml config` (syntactically valid), local Docker Compose startup (`saas-mongo` and `saas-redis` reporting `healthy`, all 5 microservices running), `curl -k https://localhost:8080/health` (`{"status":"ok"}`), and `.githooks/pre-push` gate passing 100%. ✅

## Reviewer/Admin KYB-KYE UI Removal per ADR-0013

- **Implementation Detail**: Enforced ADR-0013 security scope boundary by removing all administrative KYB/KYE reviewer screens (`kyb_kye_review_screen.dart`), document viewer dialogs (`document_viewer_dialog.dart`), AppBar actions (`reviewer_queue_button`), and dead provider methods (`fetchPendingSubmissions`, `fetchDocumentBytes`, `reviewSubmission`) from the consumer mobile app (`frontend/`). Prevents bundling reviewer/admin review workflows and administrative endpoints inside the public binary where decompilation/reverse-engineering could leak administrative review logic and API structures. Annotated `STATUS.md` and updated `ADR-0013`.
- **Commit SHA**: ``ab3ef6f6f76dbeafeb40c4f79f11b3002822f87e``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), `flutter test` (100% passing), `make ci`, and `make push`. ✅


















## TrackJob Idempotency Replay Required Authentication & Per-User Key Namespacing (Pre-Auth Job Disclosure)

- **Implementation Detail**: Fixed a HIGH-severity unauthenticated information disclosure in `TrackJob` (`services/user-service/internal/handlers/jobs_handlers.go`). The Redis idempotency replay lookup (`idempotency:job:<key>`) executed BEFORE any JWT validation — the first `resolveTokenWithRole` call occurred only later in the handler. Any unauthenticated caller who obtained or guessed a victim's client-chosen `Idempotency-Key` / `X-Idempotency-Key` header / `idempotency_key` body field received the victim's full job object (pickup coordinates, payment method, participant IDs) with HTTP 200 OK and zero authentication. The lookup now runs immediately after the customer's identity is resolved from a signed JWT, and keys are namespaced per user as `idempotency:job:<userID>:<key>` (24h TTL unchanged), so cross-user key replay can never match another user's record. `saveIdempotencyKey` signature extended with the resolved user ID; all four write sites updated.
- **Commit SHA**: ``152c3d54d6d12e2ea3ac93cff5a7f98d46a686fc``
- **Verification**: New regression test `TestTrackJob_IdempotencyReplayRequiresAuthentication` passes (asserts HTTP 401 for unauthenticated key replay, asserts the victim's job ID never appears in the attacker response, and asserts authorized duplicates still return the original job with 200 OK). Existing `TestTrackJob_RedisBackedIdempotency_MultiInstanceAndTTL` updated for the namespaced key format and passing. Full `go test ./... -count=1` in `user-service` passes (config, handlers, models, store all `ok`). ✅

## Exact-Locked Escrow Release & Refund (Reprice-Down Fund Entrapment)

- **Implementation Detail**: Fixed a HIGH-severity financial defect in `CompleteJob` and `CancelJob` (`services/user-service/internal/handlers/jobs_handlers.go`). Both handlers recomputed the settlement amount from the service's CURRENT pricing at settlement time (`svc.TenantBasePrice + dist*svc.TenantPricePerKM`, or `AgreedPrice`) and applied only an upper cap at `LockedEscrowAmount` — with no floor. When a tenant owner lowered service prices after booking (allowed any time via `UpdateService`, no job-state check), the recomputed amount fell below `LockedEscrowAmount`; the release/refund then moved only the smaller amount, permanently stranding the residual in `wallet.escrow_balance` on a job that was now `completed` or `cancelled` — unreachable by any flow, silently corrupting wallet accounting. Both handlers now settle on exactly `job.LockedEscrowAmount`. The recompute is retained solely for COD collection logging and ADR-0007 delivery/shipping reconciliation distance math (whose prior floor-then-cap composition already resolved to exactly the locked amount, so that category's behavior is unchanged). ADR-0002 wallet isolation is preserved: no release can ever draw down other jobs' escrow.
- **Commit SHA**: ``f0a2a39b82f9cef4614b73d93f01f77f3da86957``
- **Verification**: New regression test `TestEscrowRepriceDown_ReleasesAndRefundsExactLockedAmount` passes (repriced-down service; completion pays exactly 155.60 == locked with wallet-delta assertion; cancellation refunds exactly 80.00 == locked). Legacy sub-test `CompleteJob_Location_Recalculation_original_coordinates_check/Escrow_Path` updated — it had asserted the stranding outcome (10.0 recomputed payout on a 100.0 lock) as correct — and now asserts 100.0. Full `go test ./... -count=1` in `user-service` passes (config, handlers, models, store all `ok`). ✅

## Production OTP Dispatcher Fail-Fast (Removed Silent Stdout-Mock Fallback)

- **Implementation Detail**: Fixed a HIGH-severity OTP leakage path in `services/auth-service/cmd/main.go`. Outside local environments, an unset `RESEND_API_KEY` silently selected `MockSMSDispatcher`, which prints every OTP code to stdout (`[MOCK-SMS] 📱 OTP dispatched to <email> → code: <code>` plus a boxed OTP block) — i.e., every 2FA/signup/password-reset code for the entire platform landed in container logs, recoverable by anyone with log access. Extracted dispatcher selection into a testable `selectOTPDispatcher(appEnv, resendAPIKey, resendFromEmail)` helper: `local|dev|development` keep the stdout mock; every other environment now REQUIRES `RESEND_API_KEY` and returns a startup error otherwise; `main()` `log.Fatalf`s on that error so the service refuses to boot in an insecure mode. AI_CONTEXT.md's "Mock OTP SMS/Email Dispatcher" decision entry updated in the same commit to describe fail-fast semantics instead of the removed fallback.
- **Commit SHA**: ``b024bd00582141f9bdc15b6d72b7be40d3ad584b``
- **Verification**: New table test `TestSelectOTPDispatcher` passes all 4 subtests (local/dev/development → MockSMS; production+key → Resend; production without key → error mentioning `RESEND_API_KEY` with nil dispatcher; arbitrary non-local env without key → error). Full `go test ./... -count=1` in `auth-service` passes across all 10 packages. ✅

## Post-Handshake WebSocket Flood Guards & SSE Stream Registration Limits

- **Implementation Detail**: Closed two resource-exhaustion vectors. (1) `chat-service` (`services/chat-service/internal/handlers/chat.go`): the 30/min `wsLimiter` applied only at connect time; after handshake, each inbound `message` triggered an outbound `canAccessChannel` authz HTTP call, a MongoDB persist, and a hub fan-out — and each `subscribe` another authz call — all unthrottled per client. Added Redis-backed per-client limiters `chat:wsmsg` (60/min) and `chat:wssub` (30/min), checked inside `readPump` BEFORE authorization; exceeded requests receive a structured `{"type":"error","error":"rate_limited",...}` frame via a new non-blocking `sendWSError` helper and are neither persisted nor broadcast. (2) `notification-service` (`services/notification-service/internal/handlers/handlers.go`): the shared limiter guarded only `POST /notifications/send`; `GET /stream` registered SSE clients with no rate limit and no connection cap. Added a `notification:stream` registration limiter (30 opens/min per tenant identity, returning 429 JSON before SSE headers) plus an in-process concurrent-stream cap (`maxConcurrentStreamsPerTenant = 5`) using mutex-guarded slot acquire/release around the handler lifecycle.
- **Commit SHA**: ``56c8d04002cf8c58fbde97cc968d75447cfbdac3``
- **Verification**: New tests all pass: `TestWebSocket_MessageRateLimiting` (real WebSocket flood of 70 messages → at least one `rate_limited` error frame, accepted count < sent count, persisted history equals accepted count exactly), `TestStream_RegistrationRateLimiting` (30 opens OK, 31st → 429), `TestStream_ConcurrentStreamCapPerTenant` (6th concurrent stream → 429; after closing held streams, new streams admitted again). Pre-existing WS/SSE suites (`TestHandleWebSocket_RateLimiting`, `TestStreamAndVerifyAndResolve`, `TestStreamAuthScenarios`, `TestStreamTenantScopingAndIsolation`) still pass. Full `go test ./... -count=1` passes in both `chat-service` and `notification-service`. ✅

## FCM Frontend Stub Replaced With Real firebase_messaging Adapter & False Verification Claims Corrected

- **Implementation Detail**: `DefaultPushMessagingAdapter` (`frontend/lib/services/push_notification_service.dart`) was a stub: `getToken()` fabricated `'fcm-device-token-<DateTime.now().millisecondsSinceEpoch>'` strings, `deleteToken()` only debug-printed, and `onForegroundMessage` was an empty body — despite STATUS.md Phase 12 and AI_CONTEXT.md marking frontend FCM registration "[VERIFIED]". Consequence: real push delivery never worked from the Flutter client, and every login/signup/auto-login registered a garbage timestamp token into auth-service's `device_tokens` collection (multi-device upsert), polluting production data. The adapter is now genuinely backed by `firebase_messaging` (`FirebaseMessaging.instance.getToken()`/`deleteToken()`, `FirebaseMessaging.onMessage` listener with subscription management) and degrades to safe no-ops — returning null and registering nothing — when `Firebase.apps` is empty, since no build currently ships Firebase project configuration. Added `firebase_core ^2.32.0` as a direct dependency (matches the resolved transitive version). STATUS.md Phase 12 header and Commit 3 entry rewritten from "[100% COMPLETE & VERIFIED]"/"[VERIFIED]" to explicit partial-verification wording documenting the correction; AI_CONTEXT.md entry likewise corrected. End-to-end push delivery remains explicitly UNVERIFIED until `google-services.json` / `GoogleService-Info.plist` and `Firebase.initializeApp()` land in mobile builds.
- **Commit SHA**: ``aee511874be9aad86090651573c08b763b129007``
- **Verification**: New regression suite `frontend/test/default_push_adapter_test.dart` passes (without initialized Firebase: `getToken()` returns null instead of a fake token; `deleteToken()` completes; `onForegroundMessage` is a safe no-op). Existing `test/fcm_push_registration_test.dart` passes 7/7 with injected mocks. Full local gate: `flutter analyze` → "No issues found!", full `flutter test` → "+288: All tests passed!". ✅

## Atomic SETNX Idempotency Reservation & Disconnect-Safe Key Writes (TrackJob Double-Booking)

- **Implementation Detail**: Closed two residual TrackJob idempotency defects. (1) The replay check was GET-then-insert: two concurrent requests sharing one idempotency key could both miss it, both insert a job, and both lock escrow — duplicate funded bookings. `reserveIdempotencyKey` (`services/user-service/internal/handlers/handlers.go`) now atomically claims the per-user slot via Redis `SET NX` with an `__pending__` marker (24h TTL). Concurrent losers receive the winner's job as an idempotent 200 replay, or an explicit `409 duplicate_request_in_progress` while the winner is still in flight; every validation-failure exit releases the pending reservation through one deferred guard gated on a `jobRecorded` flag, so stale reservations never block legitimate retries. Redis unavailability degrades to logged non-idempotent operation, matching prior availability behaviour. (2) `saveIdempotencyKey` wrote through the inbound request context: a client disconnect between job creation and key-set cancelled the write and dropped the key, so the client's retry created a second funded booking. The function signature no longer accepts a request context — bookkeeping is unconditionally `context.Background()`.
- **Commit SHA**: ``770211ed2a8eb3fd22a67be69d8dbefef093d139``
- **Verification**: New regression tests in `idempotency_race_regression_test.go`: `TestSaveIdempotencyKey_SurvivesRequestContextCancellation` (deterministic dropped-key repro — FAIL pre-fix with "idempotency key was NOT written when the request context was canceled", PASS post-fix) and `TestTrackJob_ConcurrentDuplicateIdempotencyKey` (race repro — FAILED 25/25 pre-fix runs via `-count=25` with "GET-then-insert race reproduced ... returned 201 Created", 0/25 post-fix runs). Pre-existing idempotency suites (`TestTrackJob_RedisBackedIdempotency_MultiInstanceAndTTL`, `TestTrackJob_IdempotencyReplayRequiresAuthentication`) still pass. Full `go test ./... -count=1` in `user-service`: config/handlers/models/store all `ok`. ✅

## Rate Limiters on Fund-Moving Endpoints (CompleteJob / Reconciliation Resolve / Payouts)

- **Implementation Detail**: Four fund-related `user-service` endpoints had zero rate limiting: `POST /users/jobs/complete` (escrow release), `POST /users/jobs/reconciliation-resolve` (escrow settlement), `POST /users/wallet/payout/request`, and `GET /users/wallet/payout/requests`. An authenticated caller could invoke them without bound. Added three identity-keyed Redis limiters following the established per-endpoint architecture (ADR-0016): `user:complete_job` (30 req/min, keyed by resolved requester), `user:reconciliation_resolve` (30 req/min, keyed by resolved owner), and `user:payout` (30 req/min shared across both payout endpoints, keyed by resolved owner). All checks run immediately after JWT identity resolution so unauthenticated traffic never consumes limiter budget. Also corrected the long-standing inaccurate AI_CONTEXT.md claim that reconciliation-resolve was "rate-limited (30 req/min)" — pre-fix only the queue endpoint was.
- **Commit SHA**: ``0b06229a6a00cb50405171c1822439479a2c6d7f``
- **Verification**: Pre-fix flood repro failed all four new tests with literal output including `expected 31st RequestPayout call to be rate limited (429), got 201 (codes=[201 201 ... 201])` — thirty-one consecutive successful payout requests. Post-fix all four pass (`TestCompleteJob_RateLimiting`, `TestResolveReconciliation_RateLimiting`, `TestRequestPayout_RateLimiting`, `TestGetPayoutRequests_RateLimiting`), each asserting zero 429s within the 30-call budget and exactly a 429 on call 31. ✅

## Escrow-Failure Warning Sanitization (Cross-Tenant Wallet Balance Disclosure)

- **Implementation Detail**: On escrow-lock failure, both `TrackJob` (unfunded-booking response) and `RespondPrice` (price-acceptance failure) in `services/user-service/internal/handlers/jobs_handlers.go` embedded the raw store error — `"insufficient withdrawable balance: have %.2f, need %.2f"` — inside a client-facing `warning` JSON field. Any customer booking a job (or accepting a transport price) could therefore read the target owner's exact withdrawable balance and the requested amount, a cross-tenant financial disclosure. Both responses now carry generic warnings ("escrow lock failed — owner must deposit funds…") while the underlying error remains server-side only. Additionally hardened `NewUserService`: limiter construction is nil-safe, so a nil Redis client yields nil limiter fields (with matching absence guards on the new CompleteJob / reconciliation-resolve / payout limiter call sites) instead of wrappers around a nil-Redis limiter that panicked on first use and broke nil-Redis test harnesses.
- **Commit SHA**: ``d74f015dfe0bdafe44fd0a4f07a72695f2ef1c81``
- **Verification**: New regression tests captured the leak verbatim pre-fix (`"warning":"insufficient withdrawable balance: have 0.00, need 47.35"` present in the literal 201 response body for TrackJob; equivalent leak on RespondPrice acceptance with a zero-balance owner) and assert absence post-fix: `TestTrackJob_EscrowFailureWarningDoesNotLeakOwnerBalance` and `TestRespondPrice_EscrowFailureWarningDoesNotLeakOwnerBalance` both PASS. Full user-service module: config/models/store `ok`; handlers package green across three consecutive full runs after one transient load-related failure of `TestCompleteJob_ADR0007_Phase1_SettlementAndReconciliation` during an intermediate state (nil-limiter panic), which was root-caused to the constructor issue above and fixed in this commit rather than retried away. ✅

## Service Write-Path Coordinate Validation (Spatial Index Poisoning & Document Leak)

- **Implementation Detail**: `CreateService` and `UpdateService` (`services/user-service/internal/handlers/services_handlers.go`) accepted arbitrary coordinates — only the read path (`ListServices`) validated. Consequences observed in repro: (1) create with latitude 9999 returned 201 while MongoDB silently rejected the `2dsphere` geo index entry, poisoning proximity search results for all customers; (2) update with longitude 9999 returned a 500 whose body was the raw MongoDB driver error, echoing the entire service document (IDs, pricing, coordinates) back to the client. Both write paths now enforce `isValidCoordinate` (-90..90 / -180..180) immediately after request decoding, returning `400 invalid_coordinates` and shipping an `INVALID_COORDINATES_DETECTED` audit event consistent with the existing ListServices pattern.
- **Commit SHA**: ``6827d664f2f9b0e0b6a122bd52a1ee52ff31112c``
- **Verification**: New regression tests: `TestCreateService_RejectsInvalidCoordinates` (pre-fix literal failure: "expected 400 ... got 201" with persisted GeoJSON `"coordinates":[31,9999]`; post-fix PASS) and `TestUpdateService_RejectsInvalidCoordinates` (pre-fix literal failure: 500 body containing "Can't extract geo keys ... Longitude/latitude is out of bounds, lng: 9999"; post-fix PASS). Full user-service module suite passes (config/handlers/models/store all `ok`). ✅

## Customer Role Alias on Job History & Auth Secret-Comparison Hardening

- **Implementation Detail**: (1) `GET /users/jobs/mine` (`services/user-service/internal/handlers/jobs_handlers.go`) enforced `claims.Role != "user"` only, returning 403 to customers holding valid `"customer"`-role JWTs issued by other auth flows; both aliases are now accepted. (2) auth-service hardening in `internal/handlers/auth.go`: the `X-Gateway-Secret` comparison inside `getClientIP` (which gates XFF trust for audit attribution) switched from `==` to `subtle.ConstantTimeCompare` — a behavior-preserving change with no externally observable test; and `authenticateReviewer` gained the same empty-secret precondition already present in `GetUser`, because `subtle.ConstantTimeCompare` over two empty byte slices returns 1 and would authenticate any caller if the configured internal token were ever empty (defense-in-depth; `config.Load` already rejects empty tokens at startup).
- **Commit SHA**: ``7b7e76962e93680cb1e80094fdf45dfc6c2ab5f4``
- **Verification**: New regression test `TestGetCustomerJobs_AcceptsCustomerRoleAlias` — pre-fix literal failure: "expected 200 for role=customer on /users/jobs/mine, got 403 {"error":"access denied: customer role required"}"; post-fix PASS with exactly one job returned. Full auth-service suite passes (all 10 packages `ok`); full user-service suite passes (config/handlers/models/store all `ok`). ✅

## Authentication Precedes Location-Throttle Reservation (Unauthenticated Throttle-Window Starvation)

- **Implementation Detail**: `UpdateJobLocation` (`services/user-service/internal/handlers/jobs_handlers.go`) executed its atomic Redis throttle reservation — a Lua EVAL claiming the per-job `loc:inflight:<job_id>` slot and evaluating the minimum-interval budget — BEFORE resolving the requester's JWT. Any unauthenticated caller who knew (or guessed) a job ID could continuously claim the reservation window, causing the assigned employee's legitimate location updates to receive 429 `too_many_requests ("already in progress")`, and burning Redis EVAL capacity per attack request. `resolveTokenWithRole` is now hoisted above the reservation; the unauthenticated path returns 401 without touching Redis, and all post-reservation failure paths retain their existing in-flight cleanup.
- **Commit SHA**: ``1ff251a8b1fe323e973d7a33ce6356d97a421dfd``
- **Verification**: New regression test `TestUpdateJobLocation_NoThrottleReservationBeforeAuth` instruments the Redis client with a counting hook and asserts an invalid-token request produces zero EVAL invocations. Pre-fix literal failure: `THROTTLE RESERVATION BEFORE AUTH: unauthenticated request triggered 1 throttle EVAL call(s); authentication must precede the reservation`. Post-fix: 3/3 passes; full user-service suite passes (`go test ./... -count=1`: config/handlers/models/store all `ok`). ✅

## Subscription POST Rate Limiter & Stable Upsert ID

- **Implementation Detail**: Two defects in `POST /users/subscription`. (1) It was the only state-changing user-service endpoint without a per-endpoint limiter — 31 consecutive subscription upserts produced zero 429s. Added `subscriptionLimiter` (`user:subscription`, 30 req/min, verified-identity-keyed, post-authentication, nil-safe per the established limiter pattern). (2) Latent write defect exposed by the flood repro: `UpsertSubscription` regenerated `sub-%d` `_id` on every call, so ANY repeat upsert failed with MongoDB's immutable-`_id` error (500 from call 2 onward) — meaning tier changes after an initial POST were broken entirely. The store now preserves the tenant's existing document ID on update.
- **Commit SHA**: ``5cddfb2e92f3071fad74716975d4a2661c6a2be7``
- **Verification**: New flood regression `TestSubscriptionPOST_RateLimiting`. Pre-fix literal failure: `SUBSCRIPTION POST UNTHROTTLED: 31 consecutive POST /users/subscription requests produced no 429 (last status 500); endpoint lacks a per-endpoint rate limit` (the 500 itself demonstrating defect 2). Post-fix: limiter engages within budget, 3/3 passes; full user-service suite passes. ✅

## Server-Side Pagination for GetLedger & GetRatings (Unbounded-Response DoS Surface)

- **Implementation Detail**: `GET /users/ledger` and `GET /users/ratings` materialized every matching MongoDB document into memory and serialized it — an unbounded-response DoS surface and slow-query risk at scale. Added server-side paging in `services/user-service/internal/store/mongodb.go` via shared `clampPage` normalization with exported bounds (`DefaultLedgerPage` 100 / `MaxLedgerPage` 500; `DefaultRatingsPage` 50 / `MaxRatingsPage` 200), `SetLimit`/`SetSkip`, and newest-first sort for stable rating pages. Handlers accept `?limit=`/`?offset=` (malformed/negative values fall back to defaults) and echo the effective `limit`/`offset` alongside existing keys, keeping prior response shapes backward compatible.
- **Commit SHA**: ``617e26396b9f1e34e6269cc56e7b39834ae2ebb9``
- **Verification**: New regression tests `TestGetLedger_DefaultCapAndPagination` / `TestGetRatings_DefaultCapAndPagination`. Pre-fix literal failures: `UNBOUNDED LEDGER READ: default page returned 150 entries, want 100 (server-side default cap)` + `limit param ignored: got 150, want 10`; `UNBOUNDED RATINGS READ: default page returned 60 ratings, want 50` + both params ignored. Post-fix: all assertions pass 3/3 runs; full user-service suite passes. ✅

## HTTP Server ReadTimeout & IdleTimeout Across All 5 Microservices (Slowloris / Idle-Connection Exhaustion)

- **Implementation Detail**: Every Go HTTP server (`api-gateway`, `auth-service`, `chat-service`, `notification-service`, `user-service` `cmd/main.go`) set only `ReadHeaderTimeout: 3s` — request BODIES could trickle in indefinitely (slow-loris style resource exhaustion) and idle keep-alive connections were never reaped. All five servers now set `ReadTimeout: 30s` and `IdleTimeout: 120s`. `WriteTimeout` is deliberately unset on every server: SSE streams (`notification-service`, gateway-proxied) and long-lived responses must never be truncated by a write deadline — this preserves the streaming guarantees established by the resilience-wrapper SSE fix.
- **Commit SHA**: ``f4c29f1b8d102d95d471f2851db810c0d17d85ea``
- **Verification**: Literal grep across all 5 `cmd/main.go` files shows the identical block (ReadHeaderTimeout 3s + ReadTimeout 30s + IdleTimeout 120s, zero WriteTimeout) — output pasted in the delivery log. No unit test asserts main() literals (server construction is not extracted behind an interface; noted honestly). Verified via `go build ./...`, `go vet ./...`, and full user-service suite pass. ✅

## Account-Enumeration Oracle Closure (Login Timing + ToggleEmployee Wording/Status)

- **Implementation Detail**: Three oracles revealed whether an account exists despite uniform-looking errors. (1) `Login` (`services/auth-service/internal/handlers/auth.go`): the user-not-found branch performed NO bcrypt work while the wrong-password branch paid full cost-10 (~45ms) — a response-time side channel; not-found now compares the supplied password against `dummyBcryptHash` (a valid bcrypt digest of an unknown random string), making both paths indistinguishable in cost. (2) `ToggleEmployee` owner lookup: nonexistent owner returned `"invalid owner credentials or owner does not exist"` vs wrong-password `"…password does not match"` — both now return identical `(403, "invalid owner credentials")` with dummy-hash timing parity on the not-found path. (3) `ToggleEmployee` employee resolution: nonexistent employee returned 404 vs foreign-tenant employee 400 with identical message text — both now return `(400, "employee not found or not authorized for this owner")`.
- **Commit SHA**: ``d0cb4b2a0d938dd778dbbb8fb22d9bd01085361d``
- **Verification**: New regression tests. Pre-fix literal failures: `OWNER EXISTENCE ORACLE: wrong-password → (403, {"error":"invalid owner credentials or password does not match"}); nonexistent-owner → (403, {"error":"invalid owner credentials or owner does not exist"})`; `EMPLOYEE EXISTENCE ORACLE: foreign-tenant employee → (400, …); nonexistent employee → (404, …)`; timing test pre-fix would show sub-millisecond unknown-email path (post-fix averages logged: `avg unknown-email=45.1ms avg wrong-password=44.9ms`, threshold 20ms floor catches a regression to no-bcrypt). Two vacuous-test traps were caught during repro and fixed: KYC-gate short-circuit (both employee probes stopped at `KYC approval is pending` until owner2 was approved via `UpdateKYCStatus`) and IP-lockout interaction (probes reordered after signup, counts kept under the lockout threshold). Post-fix: all oracle tests pass 3+/5+ consecutive runs; full auth-service suite passes (`go test ./... -count=1`: handlers/models/otp/otpcrypto/storage/store all `ok`). ✅

## Reviewer & Support-Agent Token Hashing at Rest (+ Serialization-Leak Guard)

- **Implementation Detail**: KYB/KYE reviewer tokens (`auth-service`) and support-agent bearer tokens (`chat-service`) were stored as plaintext in MongoDB — any database compromise yielded every administrative credential. `SupportAgent.Token` additionally carried a live `json:"token"` tag, serializing the credential into any accidental marshal. Both stores now persist SHA-256 hex digests on write (`hashToken` / `hashAgentToken`); lookups hash the presented credential before querying, with a single legacy-plaintext fallback query preserving pre-hardening rows during the migration window (documented; re-onboarding rotates those). The agent struct's token is now `json:"-"`. Onboarding CLI tools (`onboard-reviewer`, support-agent creation) inherit the hashing automatically by writing through the same store methods.
- **Commit SHA**: ``dba25a27aab3c21adf99de6e4458bfb41206d5d1``
- **Verification**: New regression tests `TestReviewerTokenHashedAtRest` / `TestSupportAgentTokenHashedAtRest` read the raw persisted document via `DatabaseForTesting()` / direct collection access. Pre-fix literal failures: `PLAINTEXT TOKEN AT REST: reviewers collection stores the raw bearer token "rvw-plaintext-secret-…" want digest "46488afe78c6..."`; same for support_agents plus `TOKEN SERIALIZATION LEAK: marshalled agent contains token material: {"agent_id":"agent-hash-1",...,"token":"agt-plaintext-secret-…"}`. Post-fix: 3/3 passes each; legacy chat store test updated to assert the hashing contract; full auth-service AND chat-service suites pass. ✅

## Reviewed Decision: ToggleEmployee Owner Password in Request Body (Accepted, Documented)

- **Decision**: The owner re-authentication password for employee freeze/unfreeze remains in the request body (`owner_password`). **Rationale**: it is required for genuine step-up authentication of a destructive action; transport is exclusively TLS/mTLS; the value is never logged (all ToggleEmployee log lines audited — emails only), never persisted, never serialized back; enumeration/timing oracles around this path were closed in commit `d0cb4b2a0d938dd778dbbb8fb22d9bd01085361d`. Removing the field would require a coordinated backend+frontend contract migration (short-lived step-up token) that cannot land safely in a backend-only parallel session against an unreleased frontend branch. **Flagged for future hardening**: dedicated re-auth endpoint issuing a short-lived step-up token.

## FCM Client No Longer Sends X-Internal-Token to External Host

- **Implementation Detail**: `notification-service`'s FCM client (`services/notification-service/internal/fcm/fcm.go`) attached `X-Internal-Token` to every push request, including those addressed to the default `https://fcm.googleapis.com/...` endpoint when no internal relay was configured — leaking a shared intra-cluster secret to an external host. The client now records whether an explicit `FCMEndpointURL` relay was configured and attaches the header ONLY in that mode; default Google-mode requests carry no internal auth material.
- **Commit SHA**: ``9167d87485430d872bbe24b28241ec356808a6a0``
- **Verification**: New white-box regression `TestFCMPush_NoInternalTokenToGoogle` intercepts a default-mode client's outbound call via httptest (endpoint overridden without changing endpoint MODE). Pre-fix literal failure: `INTERNAL TOKEN LEAKED TO EXTERNAL HOST: X-Internal-Token="secret-internal-token" was sent to the default (Google) endpoint`. Companion test `TestFCMPush_InternalTokenPresentOnCustomRelay` asserts relay mode still authenticates. Full notification-service suite passes (`go test ./...`: config/fcm/handlers/hub all `ok`). ✅

## Process Note: Missed Test Files in c618430

- **Detail**: Two store test files updated by the GetLedger/GetRatings signature change were left unstaged in commit `617e26396b9f1e34e6269cc56e7b39834ae2ebb9`; committed separately as `3e88844cd5893848c9e0d52280fcec7fda5593db` (test-only, mechanical `(0,0)` default-page args). Recorded for transparency per repo honesty rules.

## [TRAFFIC] Access-Log Injection Sanitization (api-gateway)

- **Implementation Detail**: The gateway's access-log middleware interpolated the decoded `r.URL.Path` verbatim into the `[TRAFFIC]` line under a `#nosec G706` claim that injection was "not possible" — but an encoded `%0A`/`%0D` in the request path survives URL decoding and forges additional log lines. CR/LF bytes are now replaced with spaces before interpolation, and the stale nosec rationale corrected to describe the actual mitigation.
- **Commit SHA**: ``9ab8ef3d9269ec95fe511233f5531165319e1488``
- **Verification**: New output-capture regression `TestLogging_TRAFFICSanitizesNewlinesInPath`. Pre-fix literal captured log: `[TRAFFIC] GET /api/v1/users/services\n[FAKE]\rinjected → 200 (2µs)` (single request, two visual log lines). Post-fix: assertion passes; full api-gateway suite passes. ✅

## Device-Token Platform Whitelist (auth-service)

- **Implementation Detail**: `POST /auth/device-token` (`services/auth-service/internal/handlers/auth.go`) accepted any `platform` string and persisted it verbatim into `users.device_tokens[].platform`. Added a strict whitelist — `android` | `ios` | `web`, empty keeping the store's existing `android` default — rejecting anything else with 400 before any write.
- **Commit SHA**: ``2bd3755d99f094db5539a88003e982726bc87922``
- **Verification**: New regression `TestDeviceToken_PlatformWhitelist`. Pre-fix literal failure: `ARBITRARY PLATFORM ACCEPTED: platform="windows-phone;DROP" got 200 (want 400)`. Post-fix passes; full auth-service suite passes. ✅

## Atomic OTP Consumption via Ciphertext CAS (QA Audit Q7)

- **Implementation Detail**: Independent QA audit finding. `MongoDB.VerifyOTP` (`services/auth-service/internal/store/mongodb.go`) validated the submitted code against a snapshot read and then performed an UNCONDITIONAL consume write filtered only by `{email}`. Consequences: (1) N concurrent submits of one valid code all passed the compare and all succeeded — repro showed **12 of 12 workers consuming the same OTP in every round**, i.e. twelve login JWTs from a single 2FA code; (2) a concurrent `SetOTP` (resend flow) interleaving with an in-flight verify was overwritten on stale evidence — the newest issued code destroyed, superseded codes still accepted. The consume is now an optimistic CAS: `FindOneAndUpdate` filtered on `{email, otp_code: <exact ciphertext validated>}`. AES-GCM's per-encryption random nonce makes every issued code's ciphertext unique, so the stored value doubles as a one-time handle: resends supersede it, competing verifiers invalidate it. Generic `invalid OTP` rejection preserved for anti-enumeration; at-rest crypto posture unchanged (no plaintext-equivalent hash introduced).
- **Commit SHA**: ``457037cd1bb81c01d04833d3fe96fdd0a65230f7``
- **Verification**: New concurrency regression `TestVerifyOTP_ConcurrentSubmitConsumesExactlyOnce`: 12 workers × 8 rounds barrier-started against one valid code, asserting exactly one success per code. Pre-fix literal failure: `round 0..7: OTP consumed 12 times` → `OTP CONSUMED MULTIPLE TIMES BY CONCURRENT SUBMITS OF ONE CODE across 8 rounds`. Post-fix: 5/5 consecutive `-count=5` passes with zero multi-consumptions; full auth-service suite green (`go test ./... -count=1`: config/handlers/models/otp/otpcrypto/storage/store all `ok`, including existing login-2FA and reset-password flows). ✅

## GetRatings Raw-ID Fall-Through Restricted by Target Role (QA Audit Q24)

- **Implementation Detail**: Same alias-shadowing class as the fixed GetJob bug: `GetRatings` (`services/user-service/internal/handlers/ratings_handlers.go`) validated the requester's JWT and then discarded the claims; a target `user_id` failing JWT resolution fell through as the raw lookup key, so any authenticated principal could read any user's rating history including reviewer identities and comment text (pre-fix literal repro: `RAW CUSTOMER TARGET LEAKED: status=200, ratings=2 for unresolved target 'cust-victim-raw'`). Contract decision C': business reputation stays publicly queryable by raw ID — the ADR-0014 directory/marketplace passes `widget.tenantId` as a raw owner ID and blanket rejection would break that product flow — while customer rating histories (private blind-feedback data) now require the customer's own resolvable token. Unresolved raw targets are classified via new nil-safe `fetchUserRole` internal call; customer/unknown targets receive 403. RateJob's analogous `rated_user` loose fallback was independently verified contained by pair-equality authz against server-stored job parties and left unchanged. Legacy big-suite mock extended with an `emp-` prefix branch so raw employee targets classify correctly.
- **Commit SHA**: ``df21c6ccb65979d283486a1cb9adc43aea7fd9db``
- **Verification**: New regression test `TestGetRatings_RawCustomerTargetRejected_BusinessTargetsStayPublic` (role-aware mock harness): pre-fix literal failure quoted above; post-fix 3/3 passes asserting (1) raw owner target still 200 (marketplace contract), (2) raw customer target 403, (3) customer's own token still 200 for their history. Full user-service suite green after two follow-ups the fix surfaced: nil-safe guard for hand-built harnesses (nil `authClient` previously panicked in `read_rate_limiters_test`), and the legacy mock extension. ✅
- **Follow-up (CI blocker, pre-push)**: CI's `gosec@latest` gained a taint rule (G704, "SSRF via taint analysis", CWE-918) that flags `fetchUserRole`'s `http.NewRequest` — the request-derived ratings `targetUserID` reaches the internal lookup URL as tainted data. The suppression added by ``e6ac002`` sat on the `authClient.Do` line while gosec attributes the finding to `NewRequest`, so the marker never engaged and a mid-flight working-tree REVERT of this entire fix was drafted on that basis (rationale claimed evidence in `scratch/qa_audit/`, which contains no such evidence; sibling sites `checkKYC`/`verifyEmployeeAssignment` use the identical call shape but are unflagged because their IDs are not request-tainted). Resolution: suppression relocated onto the flagged sink per repo `#nosec` convention (host is trusted internal config; ID is `url.QueryEscape`'d into a query parameter of our own auth-service); verified `gosec -quiet ./...` exits 0 and the revert was discarded. Commit ``c12580a``.

## Empty-Secret Guards on All X-Internal-Token Comparators (QA Audit Q23)

- **Implementation Detail**: Independent QA audit finding. Eight comparators across four services authenticated internal callers via `subtle.ConstantTimeCompare` with no empty-config check; since `ConstantTimeCompare("","")==1`, any handler constructed with a blank configured token treated every bearerless request as an internal service call. Worst site: user-service `CompleteJob` — role checks skipped, escrow release / COD settlement reachable (reproduced live pre-fix: `EMPTY-SECRET INTERNAL AUTH ACCEPTED: CompleteJob settled job "job-q23-complete" with no token and no requester identity when the configured secret is empty`). Loaders fail-fast on missing env today; these guards pin the invariant so a harness/refactor bypassing config.Load() cannot reopen unauthenticated fund movement or forged broadcasts. Guard pattern mirrors the two pre-existing correct auth-service sites: reject when configured secret is empty OR comparison fails.
- **Sites covered**: user-service CompleteJob / GetJob (raw doc read) / CancelJob; chat-service BroadcastLocation; notification-service Send + BroadcastJobAlert; api-gateway /health/internal + admin version-config PUT.
- **Commit SHA**: ``804c3900b4e811df7eed520b83b5c7c18e6aff8d``
- **Verification**: Representative repro test `TestCompleteJob_EmptyInternalTokenNeverAuthenticates` (handler constructed with empty secret post-construction, simulating loader bypass): pre-fix literal acceptance quoted above; post-fix rejects with 400 requiring requester identity, 3/3 passes. Remaining seven sites are the identical mechanical guard, verified by grep counts per service (2 each for notif/gateway) plus build/vet/test across all four services and full suites green. ✅
- **CORRECTION (session re-audit)**: The claim above that `804c390` covered CancelJob was FALSE — its diff never touched the site, and the "verified by grep counts" check missed it. The CancelJob comparator at the "Resolve requester" step in `jobs_handlers.go` remained unguarded until follow-up commit ``84a8c49`` added the identical guard plus `TestCancelJob_EmptyInternalTokenNeverAuthenticates`. Exploitability honesty: at THIS site the pre-guard gap could not move funds — the internal path still routes requester_id through JWT resolution and pair-equality against server-stored job parties, so raw attacker-chosen IDs fail 401 before any state change; fixed for invariant uniformity and pinned against future refactors dropping that downstream validation. Repo-wide sweep for other unguarded comparators found exactly one more same-class site OUTSIDE this finding's X-Internal-Token scope: auth-service `getClientIP`'s `X-Gateway-Secret` comparator (`auth.go`, gates XFF trust for audit attribution only) — still OPEN, flagged for follow-up. Local test-infrastructure note: during verification the shared `saas-mongo` was found requiring root auth, silently SKIPping all mongo-backed user-service tests (skip-as-pass); suites were re-run against a dedicated no-auth container before any green claim.

## Reviewer Credential Confirmation Compared Raw Token Against Digest-At-Rest Row

**Date**: 2026-08-26
**Severity**: High (complete authentication failure for a credential class — not an auth bypass)
**Related Commit SHA**: ``33afe307875e1c929445909c940f1a381802fd37``

- **Defect**: `authenticateReviewer` (auth-service) confirmed the candidate row with
  `ConstantTimeCompare(rev.Token, presentedRaw)`. Since the at-rest hashing migration,
  `AddReviewer` stores only `sha256(raw)` — so this comparison could never succeed for any properly
  onboarded reviewer. Net effect: every digest-row reviewer received 401 on all `/auth/kyb-kye/*`
  endpoints; only legacy plaintext rows (via `GetReviewerByToken`'s fallback lookup) could authenticate.
  Discovered live while onboarding the first production reviewer for kyc-reviewer-console: valid raw
  credential → HTTP 401 through the full Caddy→console→auth-service chain despite the stored digest
  verifiably matching the presented token.
- **Why tests missed it**: handler suites set `X-Reviewer-Token` to `reviewer.Token` AFTER calling
  `AddReviewer`, which mutates the struct field to the digest — i.e., tests authenticated with the
  digest-as-header, a presentation no real client can produce. Store-level regression test
  (`TestReviewerTokenHashedAtRest`) validated lookup but never the handler's confirmation step.
- **Fix**: exported `store.MatchesStoredReviewerCredential(stored, presented)` performing era-aware
  constant-time confirmation (digest-vs-hash(presented) OR raw-vs-raw), used by the handler.
- **Regression tests**: `reviewer_credential_era_test.go` — (1) raw issued credential authenticates
  against a digest-at-rest row through `GetPendingKYBKYESubmissions`; (2) legacy plaintext rows keep
  authenticating via the fallback path. Verified locally against live Mongo
  (`MONGO_URI=... go test -run TestAuthenticateReviewer -v`: both PASS); full auth-service suite green.

## Console Security Hardening: Reviewer Login Rate Limiting & Constant-Time Token Comparison Sweep

- **Implementation Detail**:
  1. **Reviewer Login Rate Limiting (auth-service & shared/infra)**: Implemented `ReviewerRateLimiter` in `shared/infra/ratelimit/ratelimit.go` enforcing a 3 failed attempts threshold within a sliding window, triggering a 5-minute (300s) lockout on both client IP (`clientIP`) and attempted reviewer token SHA-256 hash (`hex.EncodeToString(sha256.Sum256([]byte(token)))`). Atomic Lua script resets the attempt counter upon lockout engage to prevent escalating-lockout spirals. Integrated into `services/auth-service/internal/handlers/limiter.go` and `authenticateReviewer` in `services/auth-service/internal/handlers/auth.go`. When locked out, all reviewer-gated endpoints (`VerifyReviewer`, `GetPendingKYBKYESubmissions`, `ReviewKYBKYESubmissions`, `ViewDocument`, `GetAccounts`, `SuspendAccount`, `ReactivateAccount`) return HTTP 429 Too Many Requests (`{"error": "too many failed reviewer login attempts. Please try again in %.0f seconds."}`). Successful authentication resets the failure counter for both IP and token hash.
  2. **Constant-Time Token Comparison Sweep**: Full sweep across both `saas-core` and `kyc-reviewer-console` for plain `!=` and `==` secret comparisons:
     - Fixed plain `!=` comparison on `internalToken` in `services/chat-service/internal/handlers/admin_tickets.go:29` to `c.internalServiceToken == "" || subtle.ConstantTimeCompare([]byte(internalToken), []byte(c.internalServiceToken)) != 1`.
     - Added empty-secret guard to `X-Gateway-Secret` comparison in `services/auth-service/internal/handlers/auth.go:1342` (`getClientIP`).
     - Confirmed all other internal tokens and credentials across `auth-service`, `user-service`, `chat-service`, `notification-service`, `api-gateway`, and `shared/infra` use constant-time comparisons.
- **Commit SHA**: ``11a97ecffbc998112decbba53b8bbf2062915142``
- **Verification**:
  - `shared/infra/ratelimit/ratelimit_test.go`: `TestReviewerRateLimiter_LockoutAfter3Failures`, `TestReviewerRateLimiter_FastForwardClearsLockoutAndResetsCounter`, `TestReviewerRateLimiter_ResetOnSuccessClearsFailures` (100% pass).
  - `services/auth-service/internal/handlers/reviewer_ratelimit_test.go`: `TestReviewerLogin_RateLimiting_3Attempts5MinLockout` verifies 3 failed attempts return 401, 4th attempt returns 429 even with valid token, miniredis fast-forward past 300s clears lockout and permits 200 OK, and successful login before 3 failures resets counter.
  - Full `gosec` security scanner on all 6 modules in `saas-core` and `kyc-reviewer-console` (0 issues).
  - Full test suites across all services passing.

## Offered Courier Job Details Access During Dispatch Cascade (QA Audit #2 F-01)

- **Implementation Detail**: In `services/user-service/internal/handlers/jobs_handlers.go:GetJob`, the authorization check previously treated unassigned jobs (`job.EmployeeID == ""`) as denying employee read access, which broke the cascade UX by returning 403 when the offered courier attempted to inspect job pickup/dropoff details before accepting. Updated the authorization check to permit access if `claims.Role == "employee" && job.Status == models.JobStatusPendingDispatch && job.CurrentOfferedEmployeeID == claims.UserID`. This is implemented with the identical root authorization rule as Part B's early chat access (`services/chat-service/internal/handlers/chat.go`), ensuring unified authorization semantics across job-read and chat-read pathways.
- **Commit SHA**: ``c2911322da031261e8bad8c9a05388e6443e1481``
- **Verification**: New repro test `TestCascade_OfferedCourierCanViewJobDetails_F01` in `cascade_dispatch_repro_test.go`. Pre-fix literal failure: `F-01 Repro: offered courier received 403 Forbidden on GetJob, expected 200 OK`. Post-fix passes; non-offered couriers remain rejected with 403 Forbidden. ✅

## Courier Double-Accept Race Prevention via Atomic CAS Lock (QA Audit #2 F-02)

- **Implementation Detail**: In `services/user-service/internal/handlers/jobs_handlers.go:AcceptJobOffer`, two concurrent accept requests from the same courier on two distinct offered jobs could both succeed because `empLoc.ActiveJobID` was only checked via a stale snapshot in memory. Added `ActiveJobID` field to `models.EmployeeLocation` and implemented atomic CAS operations `TryAcquireCourierLock` and `ReleaseCourierLock` in `services/user-service/internal/store/mongodb.go`. `TryAcquireCourierLock` conditionally sets `active_job_id = jobID` if `active_job_id` is empty (or matches a self-healing completed/cancelled job). In `AcceptJobOffer`, lock acquisition is executed before transitioning the job to active. If lock acquisition fails, the handler immediately aborts and returns HTTP 409 Conflict with `{"error": "courier_busy"}`. Lock releases are wired into `AcceptJobOffer` error handling (if subsequent steps fail), `CompleteJob` (both standard and COD paths), `CancelJob`, and `AdminResolveReconciliation`.
- **Commit SHA**: ``c2911322da031261e8bad8c9a05388e6443e1481``
- **Verification**: New concurrency repro test `TestCascade_CourierDoubleAcceptRace_F02` in `cascade_dispatch_repro_test.go`: two concurrent goroutines call `AcceptJobOffer` for the same courier on two different jobs. Pre-fix literal failure: both returned 200 OK (`job1=200, job2=200`). Post-fix: exactly one returns 200 OK and the other returns 409 Conflict (`job1=200, job2=409`). ✅

## Real-Time Force Disconnect of WebSocket and SSE Connections Upon Account Suspension (QA Audit #2 F-03)

- **Implementation Detail**: Suspended users' active WebSocket and SSE connections previously persisted indefinitely because token validation occurred only during connection establishment. In `shared/infra/jwtutil/jwt.go`, updated `RevokeAllUserTokens` to publish an `ACCOUNT_SUSPENDED` event to the Redis pub/sub channel `account:events` and exported `IsUserRevoked(userID)`. In `services/chat-service/internal/chat/hub.go`, subscribed to `account:events` via Redis pub/sub; upon receiving `ACCOUNT_SUSPENDED`, `hub.DisconnectUser` immediately closes the user's WebSocket connection and clears their active client state. Additionally, `chat.go:writePump` performs a heartbeat check against `jwtutil.IsUserRevoked`. In `services/notification-service/internal/hub/hub.go`, added `UserID` tracking to `SSEClient`, subscribed to `account:events`, and implemented `DisconnectUser` to close the SSE connection channel. In `notification-service/internal/handlers/handlers.go:HandleStream`, added a 15-second heartbeat ticker verifying `jwtutil.IsUserRevoked`.
- **Commit SHA**: ``c2911322da031261e8bad8c9a05388e6443e1481``
- **Verification**: New unit tests `TestHub_AccountSuspended_ForceClosesConnection_F03` in `chat-service` and `TestSSEHub_AccountSuspended_ForceClosesConnection_F03` in `notification-service` verify that publishing an `ACCOUNT_SUSPENDED` message to Redis immediately terminates active WebSocket and SSE client connections and closes their channels. ✅

## Cascaded Token Revocation & Location Update Guard for Suspended Tenant Employees (QA Audit #2 F-04)

- **Implementation Detail**: Suspending a tenant/owner previously left employee JWTs valid and allowed couriers to continue updating locations and accepting jobs. In `services/auth-service/internal/handlers/auth.go:SuspendAccount`, added cascaded token revocation across all employees belonging to the suspended owner (`store.GetEmployeesByOwner` matching both `owner_id` and `tenant_id`), invoking `jwtutil.RevokeAllUserTokens(emp.ID)`. In `auth-service/internal/handlers/auth.go:GetUser`, included `account_status` in the serialized user response. In `services/user-service/internal/handlers/handlers.go:verifyEmployeeAssignment`, added verification of the owner's `account_status` via `auth-service`, rejecting employees whose owner is suspended or inactive. In `services/user-service/internal/handlers/jobs_handlers.go:UpdateEmployeeLocation`, wired the `verifyEmployeeAssignment` check so suspended tenant employees cannot publish location updates.
- **Commit SHA**: ``c2911322da031261e8bad8c9a05388e6443e1481``
- **Verification**: New regression test `TestAccountSuspension_OwnerSuspensionRevokesEmployeeTokens_F04` in `auth-service/internal/handlers/account_suspension_test.go` verifies owner suspension invalidates employee tokens. Added F-04 subtest in `services/user-service/internal/handlers/employee_dispatch_pricing_test.go:TestUpdateEmployeeLocation_Endpoint` verifying location updates from suspended tenant employees are rejected with 403 Forbidden. ✅

## Escrow Lock Failure Cascading Job Cancellation & Courier Lock Release (QA Audit #2 F-05)

- **Implementation Detail**: In `services/user-service/internal/handlers/jobs_handlers.go:AcceptJobOffer`, if the owner lacked sufficient balance to lock escrow, the handler returned 500/error but left the job stranded in `pending_dispatch` with the courier offer still active. Implemented `CancelJobOnEscrowFailure` in `services/user-service/internal/store/mongodb.go`, which atomically transitions the job to `status: "cancelled"` with `cancellation_reason: "owner_escrow_lock_failed"`, clears `current_offered_employee_id` and `offer_expires_at`, and releases the courier's lock via `ReleaseCourierLock`. In `AcceptJobOffer`, on `LockEscrow` failure, `CancelJobOnEscrowFailure` is called, and `notifyCustomerEscrowLockFailed` notifies the customer via `notification-service`.
- **Commit SHA**: ``c2911322da031261e8bad8c9a05388e6443e1481``
- **Verification**: New regression test `TestCascade_EscrowLockFailureCancelsJob_F05` in `cascade_dispatch_repro_test.go` simulates escrow lock failure. Pre-fix: job remained stranded in `pending_dispatch`. Post-fix: job is atomically cancelled with reason `owner_escrow_lock_failed`, offered courier cleared, courier active job lock released, and cascade halted. ✅

## Request Body Size Limits on New Admin & Dispatch Handlers (QA Audit #2 F-06)

- **Implementation Detail**: Endpoints added during recent dispatch and admin features parsed JSON bodies directly from `r.Body` without bounding input payload sizes, exposing services to memory exhaustion (OOM) from oversized payloads. Wrapped `io.LimitReader(r.Body, 1<<20)` (1 MB cap) across:
  - `user-service`: `AcceptJobOffer`, `DeclineJobOffer`, `UpdateEmployeeLocation`, `AdminResolveReconciliation`, `AdminActivateSubscription`, `AdminRevokeSubscription`.
  - `chat-service`: `AdminResolveTicket`.
- **Commit SHA**: ``c2911322da031261e8bad8c9a05388e6443e1481``
- **Verification**: New regression tests `TestAdminSubscription_OversizedBodyRejected_F06` in `admin_subscription_test.go` and `TestCascade_OfferActions_OversizedBodyRejected_F06` in `cascade_dispatch_repro_test.go` confirm oversized payloads (> 1 MB) are bounded and rejected with 400 Bad Request. ✅

## Admin Subscription Activation Blocked for Suspended Tenants (QA Audit #2 F-07)

- **Implementation Detail**: In `services/user-service/internal/handlers/admin_subscription_handlers.go:AdminActivateSubscription`, an ops reviewer could activate a paid subscription plan for a tenant whose account was suspended. Added tenant account status verification via `auth-service` (`GET /auth/user?id=<tenantID>`). If the tenant user document has `account_status == "suspended"` or `!is_active`, the handler rejects activation with HTTP 403 Forbidden (`{"error": "tenant_suspended", "message": "cannot activate subscription for a suspended tenant"}`).
- **Commit SHA**: ``c2911322da031261e8bad8c9a05388e6443e1481``
- **Verification**: New repro test `TestAdminActivateSubscription_SuspendedTenantRejected_F07` in `admin_subscription_test.go`. Pre-fix literal failure: `F-07 Repro failure: expected 403 Forbidden for suspended tenant activation, got 200`. Post-fix: rejected with HTTP 403 Forbidden and `{"error":"tenant_suspended"}`. ✅

## Reviewer Lockout HTTP 429 Error Parity on ReactivateAccount

- **Implementation Detail**: In `services/auth-service/internal/handlers/auth.go:ReactivateAccount`, when `a.authenticateReviewer(r)` failed due to reviewer rate limit lockout (`ReviewerRateLimitError`), the handler previously returned `writeJSON(w, http.StatusUnauthorized, ...)` instead of `writeReviewerAuthError(w, err)` which was used by the other 6 reviewer handlers. This caused lockout rejections to return HTTP 401 instead of HTTP 429 Too Many Requests. Replaced raw 401 error response with `writeReviewerAuthError(w, err)`, aligning all 7 reviewer endpoints to return HTTP 429 with retry duration on lockout.
- **Commit SHA**: ``42f63cf413837f6300e17165617d787e5b0be4b4``
- **Verification**: Updated `services/auth-service/internal/handlers/reviewer_ratelimit_test.go:TestReviewerLogin_RateLimiting_3Attempts5MinLockout` to explicitly assert HTTP 429 Too Many Requests on `ReactivateAccount` (and `SuspendAccount`) during rate limit lockout. Suite passes (100%). ✅

## Input Payload Bounding via MaxBytesMiddleware & Stream Reader Limits (QA Audit Q19)

- **Implementation Detail**: Implemented `MaxBytesMiddleware` in `shared/infra/handlerutil/max_bytes.go` enforcing a 1 MB global cap on incoming request bodies (10 MB on multipart upload paths `/upload` and `/documents`), wired into all services (`api-gateway`, `auth-service`, `chat-service`, `notification-service`, `user-service`). Bounded inter-service response body reads in `shared/infra/resilience` to 10 MB via `io.LimitReader`. Added explicit `http.MaxBytesReader` to `WalletDeposit`.
- **Commit SHA**: ``8580a6f1a1ec3c5165052b59302360a3f9c1fe91``
- **Verification**: Repro test `TestRepro_Q19_WalletDeposit_UnboundedBodyRead` in `user-service/internal/handlers/input_validation_repro_test.go` verifies 2MB payload is rejected. Unit tests in `shared/infra/handlerutil/max_bytes_test.go` pass (100%). ✅

## Field-Level Length & Character Constraints (QA Audit Q20)

- **Implementation Detail**: Applied strict length bounds and character validations:
  - `auth-service`: Added regex and length (3-254 chars) validation for email in `Signup` and `RequestEmailChange`. In `UpdateProfile`, enforced 3-30 character bounds and character set validation for username, and capped frequent address entries to 200 characters. In `SimulateEmployeeAction`, capped action string to 255 characters. In `approve-kyc` CLI tool, capped rejection reason to 1000 characters.
  - `user-service`: In `CancelJob`, capped `reason` to 500 characters. In `RequestPayout`, capped `account_details` to 500 characters.
- **Commit SHA**: ``8580a6f1a1ec3c5165052b59302360a3f9c1fe91``
- **Verification**: Repro tests `TestRepro_Q20_Signup_InvalidEmailFormat`, `TestRepro_Q20_UpdateProfile_UsernameLengthBypass`, `TestRepro_Q20_UpdateProfile_UnboundedFrequentAddress`, and `TestRepro_Q20_AuditAction_UnboundedActionString` in `auth-service`, and `TestRepro_Q20_CancelJob_UnboundedReason` and `TestRepro_Q20_RequestPayout_UnboundedAccountDetails` in `user-service` confirm rejection of oversized inputs. ✅

## Strict Whitelisting of Payment and Payout Methods & Non-Negative Coverage Radius (QA Audit Q21)

- **Implementation Detail**: Enforced strict input sanitization and enum whitelisting:
  - `user-service`: In `CreateService`, validated that `coverage_radius_km` cannot be negative (`< 0`). In `TrackJob`, strictly whitelisted `payment_method` to `cod` and `wallet` (rejecting unknown/arbitrary strings with 400). In `RequestPayout`, strictly whitelisted `payout_method` to `bank_transfer`, `instapay`, and `vodafone_cash`.
- **Commit SHA**: ``8580a6f1a1ec3c5165052b59302360a3f9c1fe91``
- **Verification**: Repro tests `TestRepro_Q21_CreateService_NegativeCoverageRadius`, `TestRepro_Q21_RequestPayout_ArbitraryPayoutMethod`, and `TestRepro_Q21_TrackJob_ArbitraryPaymentMethod` confirm invalid and negative values are rejected with 400 Bad Request. ✅

## Pagination and Query Bounding on Services and Employee Jobs (QA Audit Q22)

- **Implementation Detail**: In `services/user-service/internal/store/mongodb.go:ListServices`, clamped `limit` and `offset` via `clampPage(limit, offset, 50, 200)` and applied `options.Find().SetLimit(limit).SetSkip(offset)`. In `services_handlers.go:ListServices`, parsed `limit` and `offset` query parameters. In `store/mongodb.go:GetJobsByEmployee`, bounded results by applying `options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}).SetLimit(100)`.
- **Commit SHA**: ``8580a6f1a1ec3c5165052b59302360a3f9c1fe91``
- **Verification**: New test case in `services/user-service/internal/handlers/list_services_test.go` confirms query parameter `limit=2` properly bounds returned services. ✅

## Pending Signup OTP Atomic Consume via FindOneAndDelete (QA Audit Q8)

- **Implementation Detail**: In `services/auth-service/internal/store/mongodb.go:GetAndConsumePendingSignup`, replaced non-atomic sequential `FindOne` followed by `DeleteOne` with an atomic `s.pendingSignups.FindOneAndDelete(ctx, bson.M{"email": email, "otp_code": pending.OTPCode})`. This prevents concurrent OTP consumption races where multiple simultaneous calls with the same OTP could pass verification.
- **Commit SHA**: ``25ba7f04b9fc2e661ae78d8fe372cd1980da1d54``
- **Verification**: New repro test `TestRepro_Q8_ConcurrentConsumePendingSignup` in `services/auth-service/internal/handlers/auth_identity_repro_test.go` confirms that among concurrent workers submitting the same valid OTP, exactly one caller succeeds and other callers receive an error indicating the OTP has already been consumed. ✅

## Public Profile Target Parameter Handling & Alias Resolution (QA Audit Q25)

- **Implementation Detail**: In `services/auth-service/internal/handlers/auth.go:GetPublicProfile`, updated parameter handling so that the target user can be specified via `id`, `user_id`, or `user_token`. If `user_token` or a JWT is provided, claims are validated to extract `claims.UserID`. Requester authentication accepts `Authorization: Bearer <token>`, `requester_token`, or `requester_id`. Also added `user_id` query parameter alias support in `GetUser`.
- **Commit SHA**: ``25ba7f04b9fc2e661ae78d8fe372cd1980da1d54``
- **Verification**: New repro test `TestRepro_Q25_GetPublicProfile_AliasAndHeaderHandling` in `services/auth-service/internal/handlers/auth_identity_repro_test.go` verifies requester authentication via `Authorization` header, target lookup via `user_id`, and JWT token target alias resolution. ✅

## Pre-DB Caller Authentication on Mutation & Inspection Endpoints (QA Audit Q26)

- **Implementation Detail**: In `services/user-service/internal/handlers/jobs_handlers.go`, moved caller authentication and token validation before `store.GetJob` in `ProposePrice`, `RespondPrice`, `CompleteJob`, `CancelJob`, and `GetJob`. Previously, querying MongoDB prior to token authentication leaked job ID existence (returning 404 vs 401/400) and allowed unauthenticated callers to impose database load.
- **Commit SHA**: ``25ba7f04b9fc2e661ae78d8fe372cd1980da1d54``
- **Verification**: New repro test `TestRepro_Q26_AuthBeforeDBLookup` in `services/user-service/internal/handlers/auth_identity_repro_test.go` verifies that requests with invalid/missing credentials are fast-rejected with HTTP 401 Unauthorized before any DB lookup occurs. ✅

## SSE Stream Bearer Token Omission in Connected Handshake (QA Audit Q27)

- **Implementation Detail**: In `services/notification-service/internal/handlers/handlers.go:Stream`, changed the initial SSE `event: connected` payload from echoing the raw secret bearer token in `data: {"client_id":"<token>"}` to emitting `data: {"client_id": userID}`. Also set `hub.SSEClient.ID` to `userID` instead of raw bearer token.
- **Commit SHA**: ``25ba7f04b9fc2e661ae78d8fe372cd1980da1d54``
- **Verification**: New repro test `TestRepro_Q27_SSEConnectedEchoesUserIDNotRawToken` in `services/notification-service/internal/handlers/q27_repro_test.go` verifies that the initial SSE connection handshake emits `userID` and contains no bearer token ciphertext. ✅

## Tenant Owner Exclusion from Dynamic In-Job Price Negotiation (Part B #5)

- **Implementation Detail**: Dynamic price negotiation during transport jobs is strictly scoped between the customer and the assigned employee courier. In `services/user-service/internal/handlers/jobs_handlers.go`, removed `"owner"` from `resolveTokenWithRole(requesterToken, "employee", "user", "customer")` in both `ProposePrice` and `RespondPrice`. Requests signed by tenant owners are now rejected fast with HTTP 401 Unauthorized.
- **Commit SHA**: ``25ba7f04b9fc2e661ae78d8fe372cd1980da1d54``
- **Verification**: New repro test `TestRepro_PartB_OwnerPriceNegotiationScope` in `services/user-service/internal/handlers/auth_identity_repro_test.go` verifies that owner tokens attempting to propose or respond to prices are rejected fast with HTTP 401 Unauthorized instead of passing role validation and hitting 403 Forbidden. ✅

## Reconciliation Escrow Zeroing & Courier Lock Release (QA Audit Q3)

- **Implementation Detail**: In `services/user-service/internal/handlers/reconciliation_handlers.go:ResolveReconciliation`, updated the `release_to_employee` branch to pass `0` instead of `amount` into `u.store.UpdateJobReconciliation(ctx, job.ID, models.JobStatusCompleted, note, "", 0)`. Previously, passing `amount` preserved a phantom locked escrow balance on the completed job document despite funds having been transferred to the tenant/employee wallet. Also added `_ = u.store.ReleaseCourierLock(ctx, job.OwnerID, job.EmployeeID, job.ID)` upon both `release_to_employee` and `refund_to_customer` resolutions to clean up courier concurrency locks.
- **Commit SHA**: ``e67dc2d392ce05f62a01e0759dec731f5b04b826``
- **Verification**: Repro test `TestRepro_Q3_ReconciliationRelease_ZeroLockedEscrow` in `services/user-service/internal/handlers/money_state_repro_test.go` verifies that `job.LockedEscrowAmount` is strictly `0.0` after reconciliation release. ✅

## Atomic Ledger Balance Calculation via FindOneAndUpdate ReturnDocument (QA Audit Q4)

- **Implementation Detail**: In `services/user-service/internal/store/mongodb.go`, eliminated stale ledger snapshot race conditions across `Deposit`, `LockEscrow`, `RequestPayout`, `RefundEscrow`, and `RollbackEscrow`. Replaced sequential `FindOne` + `UpdateOne` wallet balance mutations with atomic `s.wallets.FindOneAndUpdate(...)` using `options.FindOneAndUpdate().SetReturnDocument(options.After)`. Computed `BalanceAfter` and `BalanceBefore` directly from the atomically returned document, guaranteeing an unbroken, linear balance audit trail under concurrent deposit/lock operations.
- **Commit SHA**: ``e67dc2d392ce05f62a01e0759dec731f5b04b826``
- **Verification**: Repro test `TestRepro_Q4_LedgerBalanceAtomicReturnDocument` in `services/user-service/internal/handlers/money_state_repro_test.go` verifies that concurrent wallet operations generate distinct, sequential `BalanceBefore` values without stale snapshots. ✅

## Compare-And-Swap (CAS) State Machine Guards on Job Status & Reconciliation Updates (QA Audit Q6)

- **Implementation Detail**: In `services/user-service/internal/store/mongodb.go`, added CAS status filtering to `UpdateJobStatus` and `UpdateJobReconciliation`. `UpdateJobStatus` strictly enforces allowed pre-states (transitioning to `JobStatusCompleted` requires current status `JobStatusActive` or idempotent `JobStatusCompleted`; transitioning to `JobStatusActive` requires `$in: [JobStatusPending, JobStatusPendingDispatch, JobStatusAwaitingPriceResponse]`; transitioning to `JobStatusCancelled` excludes terminal statuses `$nin: [JobStatusCompleted, JobStatusCancelled]`). `UpdateJobReconciliation` enforces that transitioning to `JobStatusCompleted` or `JobStatusCancelled` requires current status `JobStatusEscrowReconciliationRequired` or terminal state, and setting `JobStatusEscrowReconciliationRequired` requires `$ne: JobStatusCompleted`. Both methods return `job_state_changed: ...` when matched count is zero.
- **Commit SHA**: ``e67dc2d392ce05f62a01e0759dec731f5b04b826``
- **Verification**: Repro test `TestRepro_Q6_JobStatusCAS_GuardsBypass` in `services/user-service/internal/handlers/money_state_repro_test.go` verifies that invalid state transitions (such as completing or reconciling a cancelled job) are rejected. ✅

## Atomic Tenant Subscription Upsert via UpdateOne with $setOnInsert (QA Audit Q9)

- **Implementation Detail**: In `services/user-service/internal/store/mongodb.go:UpsertSubscription`, replaced non-atomic `FindOne` followed by `ReplaceOne` with a single atomic `s.subscriptions.UpdateOne(ctx, bson.M{"tenant_id": sub.TenantID}, update, options.UpdateOne().SetUpsert(true))`. Configured `$setOnInsert` for immutable fields (`_id`, `tenant_id`) and `$set` for mutable subscription fields (`tier`, `started_at`, `updated_at`, `expires_at`, `reason`, `activated_by`, `revoked_by`), completely eliminating MongoDB immutable `_id` write alteration errors under concurrent upserts.
- **Commit SHA**: ``e67dc2d392ce05f62a01e0759dec731f5b04b826``
- **Verification**: Repro test `TestRepro_Q9_ConcurrentUpsertSubscription_NoDuplicateKey` in `services/user-service/internal/handlers/money_state_repro_test.go` verifies that 10 concurrent upsert calls for a new tenant succeed without errors. ✅

## Atomic Field-Level Updates in UpdateService (QA Audit Q10)

- **Implementation Detail**: Added `UpdateServiceFields(ctx, id, tenantID, fields)` to `services/user-service/internal/store/mongodb.go` using atomic `FindOneAndUpdate` with `options.After`. Updated `UpdateService` in `services/user-service/internal/handlers/services_handlers.go` to construct a selective `bson.M` containing only explicitly provided fields (`category`, `name`, `tenant_base_price`, `tenant_price_per_km`, `location`, `photo_url`, `address`, `working_hours`, `coverage_radius_km`) rather than overwriting the entire document from a stale in-memory struct snapshot. This prevents concurrent partial updates from clobbering each other.
- **Commit SHA**: ``e67dc2d392ce05f62a01e0759dec731f5b04b826``
- **Verification**: Repro test `TestRepro_Q10_UpdateService_ConcurrentFieldLevelClobber` in `services/user-service/internal/handlers/money_state_repro_test.go` verifies that concurrent updates to different fields (e.g. `address` and `tenant_base_price`) are both atomically preserved. ✅

## Atomic Device Token Upsert via Positional Update & Guarded Push (QA Audit Q11)

- **Implementation Detail**: In `services/auth-service/internal/store/mongodb.go:UpsertDeviceToken`, replaced the sequential `$pull` followed by `$push` pattern with an atomic two-phase operation: positional `$set` on `device_tokens.$.platform` and `updated_at` if the token already exists, falling back to an atomic `$push` guarded by `device_tokens.token: {"$ne": tokenStr}`. If concurrent requests race to register the same device token, only one push succeeds while the other safely refreshes the existing entry, completely preventing duplicate FCM token array entries.
- **Commit SHA**: ``c57b226b76b13ae8cc91810a8f979b6ad75a168c``
- **Verification**: Dedicated repro test `TestUpsertDeviceToken_ConcurrentNoDuplicates` in `services/auth-service/internal/store/audit_token_repro_test.go` verifies that 20 concurrent goroutines registering the identical device token result in exactly 1 array element. ✅

## Cryptographic Random Audit Log Identifiers & Error Surfacing (QA Audit Q12)

- **Implementation Detail**: In `services/auth-service/internal/store/mongodb.go:AppendAudit`, replaced clock-dependent, non-cryptographic identifier generation (`fmt.Sprintf("audit-%d", time.Now().UnixNano())`) with 128-bit cryptographically secure random identifiers generated via `crypto/rand` (`audit-[0-9a-f]{32}`). Updated the `AppendAudit` signature to return an `error` rather than silently swallowing database insertion failures, and updated callers across `RecordAction`, `ReviewKYC`, `SuspendAccount`, and `ReactivateAccount` in `services/auth-service/internal/handlers/auth.go` to handle or log insertion errors.
- **Commit SHA**: ``c57b226b76b13ae8cc91810a8f979b6ad75a168c``
- **Verification**: Dedicated repro test `TestAppendAudit_CryptoIDAndError` in `services/auth-service/internal/store/audit_token_repro_test.go` verifies cryptographic hex ID format and confirms error propagation on cancelled context. ✅

## Compare-And-Swap Support Ticket Resolution & HTTP 409 Conflict Handling (QA Audit Q13)

- **Implementation Detail**: In `services/chat-service/internal/store/mongodb.go:ResolveTicket`, added atomic Compare-And-Swap (CAS) guard `status: bson.M{"$ne": "resolved"}` using `FindOneAndUpdate`. When attempting to resolve a ticket that has already been marked resolved, the store returns `ErrTicketAlreadyResolved`. In `services/chat-service/internal/handlers/chat.go:HandleResolveTicket`, added explicit conflict detection mapping `ErrTicketAlreadyResolved` to HTTP 409 Conflict with `{"error": "ticket is already resolved"}`. Marked legacy support-agent resolution route as deprecated in favor of `AdminResolveTicket` per ADR-0023.
- **Commit SHA**: ``c57b226b76b13ae8cc91810a8f979b6ad75a168c``
- **Verification**: Repro tests `TestResolveTicket_CAS_AlreadyResolved` in `services/chat-service/internal/store/ticket_agent_repro_test.go` and `TestHandleResolveTicket_ConflictWhenAlreadyResolved` in `services/chat-service/internal/handlers/resolve_ticket_repro_test.go` verify CAS conflict rejection and HTTP 409 status code. ✅

## Automatic Stranded Support Agent Discovery & Recovery Sweeper (QA Audit Q14)

- **Implementation Detail**: Added `SweepStrandedAgents(ctx context.Context) (int64, error)` in `services/chat-service/internal/store/mongodb.go` and added `CurrentTicketID` to `SupportAgent` struct. The sweeper finds agents in `busy` status whose referenced `current_ticket_id` either does not exist or has already reached a terminal state (`resolved` or `closed`), resetting their status to `available` with `current_ticket_id` cleared. Integrated sweeper into `services/chat-service/cmd/main.go` on startup to clean up ungraceful shutdown states.
- **Commit SHA**: ``c57b226b76b13ae8cc91810a8f979b6ad75a168c``
- **Verification**: Dedicated test `TestSweepStrandedAgents` in `services/chat-service/internal/store/ticket_agent_repro_test.go` verifies automatic recovery of agents stranded by missing tickets, empty ticket IDs, or already resolved tickets while leaving valid active agents untouched. ✅

## App Version Configuration Persist-First & Monotonic Revision Sequence (QA Audit Q15)

- **Implementation Detail**: In `services/api-gateway/internal/version/version.go`, added monotonic `Revision int64` to `PlatformVersions`. In `UpdateConfig`, inverted the mutation sequence so that the new configuration is persisted to MongoDB first using `FindOneAndUpdate` with `$inc: bson.M{"revision": 1}` before modifying the in-memory cache `s.cached`. If MongoDB persistence fails, in-memory cache remains uncorrupted and retains the previous valid version configuration.
- **Commit SHA**: ``c57b226b76b13ae8cc91810a8f979b6ad75a168c``
- **Verification**: Unit test `TestVersionStore_MongoDB_PersistBeforeCacheAndRevision` in `services/api-gateway/internal/version/version_test.go` verifies monotonic revision incrementing and proves that in-memory cache is not corrupted when MongoDB updates fail. ✅

## Redis Pub/Sub Dynamic Channel Subscription Serialization (QA Audit Q16)

- **Implementation Detail**: In `services/chat-service/internal/chat/hub.go`, added a dedicated `subMu sync.Mutex` and `syncRedisSubscription` helper method. All dynamic Redis Pub/Sub subscriptions and unsubscriptions across `Subscribe`, `Unsubscribe`, `Unregister`, and `DisconnectUser` are now strictly serialized through `subMu` while inspecting the latest local client count under read lock. This eliminates out-of-order execution races where a rapid unsubscribe followed by a subscribe could leave Redis in an unsubscribed state for active channels.
- **Commit SHA**: ``c57b226b76b13ae8cc91810a8f979b6ad75a168c``
- **Verification**: Concurrency test `TestHub_RedisPubSub_SubscribeUnsubscribe_Serialized` in `services/chat-service/internal/chat/hub_concurrency_repro_test.go` verifies thread-safety and accurate subscription state under rapid concurrent join/leave operations with `-race` enabled. ✅

## Idempotent WebSocket Client Channel Closure & Close Panic Prevention (QA Audit Q17)

- **Implementation Detail**: In `services/chat-service/internal/chat/hub.go`, added `closeOnce sync.Once` and `CloseSend()` method to `Client` struct. Replaced direct `close(client.Send)` invocations across `DisconnectUser`, `Close`, and `Unregister` with `client.CloseSend()`. This ensures the outbound message buffer channel is closed at most once, eliminating `close of closed channel` panics during concurrent client disconnections and hub shutdowns.
- **Commit SHA**: ``c57b226b76b13ae8cc91810a8f979b6ad75a168c``
- **Verification**: Concurrency tests `TestClient_CloseSend_Idempotent` and `TestHub_Close_ConcurrentWithUnregister` in `services/chat-service/internal/chat/hub_concurrency_repro_test.go` verify safe concurrent channel closure and shutdown without panics with `-race` enabled. ✅

## Broad Paid-Tier Gating Across All Mutating Owner Endpoints (Part A #3)

- **Implementation Detail**: Enforced broad paid-tier membership check (`models.PlanPaid`) across all 11 owner-facing mutating endpoints in `user-service` and `auth-service`. Free-tier owner accounts are strictly restricted to registration, profile inspection, and catalog viewing (read-only). All mutating endpoints (`CreateService`, `UpdateService`, `WalletDeposit`, `RequestPayout`, `ResolveReconciliation`, `TrackJob` [when owner token], `CompleteJob` [when owner], `CancelJob` [when owner], `RateJob` [when owner rating], `UpdateJobLocation`, and `ToggleEmployee` [via internal `/users/subscription/internal` endpoint]) reject Free-tier owners with HTTP 402 Payment Required (`{"error": "upgrade_required", "message": "<Feature> requires a paid subscription."}`) and emit an `UPGRADE_REQUIRED` security event. Updated `frontend/lib/core/error_messages.dart` to map status code 402 to `ErrorMessages.paymentRequired` ("A paid subscription is required to perform this action. Please upgrade to continue."). Documented full catalog reference matrix in `docs/architecture/tier-matrix.md`.
- **Commit SHA**: ``63664c8332d5a5bd26e9acef280b03d1b73194e1``
- **Verification**: Verified via `services/user-service/internal/handlers/paid_tier_gating_matrix_test.go` (10 mutating endpoints returning 402 for Free tier, 6 read-only endpoints returning 200 for Free tier, mutating endpoints succeeding for Paid tier), `services/auth-service/internal/handlers/auth_paid_tier_gating_test.go` (asserting 402 for Free owner toggle vs 200 for Paid owner toggle), and `frontend/test/error_messages_test.dart` (asserting 402 friendly message mapping). Full test suites in `user-service`, `auth-service`, and `frontend` pass 100%. ✅
## Scope Refinement for Paid-Tier Gating to Mutating Owner Endpoints (Part A #3)

- **Implementation Detail**: Refined paid-tier gating scope to focus strictly on mutating owner operations (`CreateService`, `UpdateService`, `WalletDeposit`, `RequestPayout`, `ResolveReconciliation`, `UpdateJobLocation`, and `ToggleEmployee`). Reverted accidental gating on customer job creation and courier completion/rating actions (`TrackJob`, `CompleteJob`, `CancelJob`, `RateJob`) which are end-user and courier workflows. Seeded `models.PlanPaid` subscription fixtures across regression test suites.
- **Commit SHA**: ``753a78b8396c65e1fa6da488e533d013d465f7cb``
- **Verification**: Verified via `services/user-service/internal/handlers/paid_tier_gating_matrix_test.go` and the full `services/user-service/...` and `services/auth-service/...` test suites passing 100%. ✅

## Single-Job Detail Information Disclosure Prevention (GET /users/jobs/get)

- **Implementation Detail**: Eliminated backend-to-frontend information disclosure on `GET /users/jobs/get` (`services/user-service/internal/handlers/jobs_handlers.go:GetJob`). Previously, the single-job detail endpoint returned the raw internal `models.Job` struct directly for all authenticated participants, leaking sensitive escrow locks (`locked_escrow_amount`), operator reconciliation notes (`reconciliation_note`), escrow failure reasons (`escrow_failure_reason`), sequential dispatch candidate lists (`offered_employee_ids`), internal coordinates (`booked_distance`, `assigned_employee_location`), and courier offer scoping (`current_offered_employee_id`, `offer_expires_at`). Replaced the raw struct return with role-tailored DTOs:
  - **Customer**: Returns `models.CustomerJobResponse`, omitting all internal escrow, reconciliation, dispatch candidates, and operator fields. Added `CurrentLocation` to `CustomerJobResponse` to preserve active courier tracking coordinates.
  - **Owner**: Returns `models.OwnerJobResponse`, preserving legitimate access to escrow, reconciliation details, and employee/customer identifiers. Added `CancellationReason` to `OwnerJobResponse`.
  - **Assigned/Offered Courier**: Introduced `models.EmployeeJobResponse` (and constructor `NewEmployeeJobResponse`) in `services/user-service/internal/models/models.go`. Omits internal reconciliation notes, escrow failure reasons, candidate employee lists, booked distance, and raw employee coordinates. Scopes `CurrentOfferedEmployeeID` and `OfferExpiresAt` exclusively to the courier who currently holds the active offer; unoffered couriers cannot view offer timers or candidate identifiers.
  - **Internal Services**: Preserved raw `models.Job` struct return for internal callers authenticated via `X-Internal-Token` (`isInternal == true`).
  - **Courier Listing**: Updated employee job listing (`id == ""`) to map to `[]models.EmployeeJobResponse`.
- **Commit SHA**: ``7184fbceac850396dbd1b24b39a8ad530e858725``
- **Verification**: Verified via unit tests in `services/user-service/internal/models/models_test.go` (`TestNewEmployeeJobResponse_FiltersInternalFields`, `TestNewCustomerJobResponse_ExcludesLeakedFields`) and comprehensive integration test suite `services/user-service/internal/handlers/job_detail_leak_prevention_test.go` (`TestGetJob_RoleBasedDTOFiltering` with 8 subtests covering customer redaction, owner full detail, internal raw struct, assigned courier filtering, offered courier scoping, unoffered courier 403, attacker 403, and employee listing filtering). Flutter analyze (0 issues) and test suite (532/532 passing) confirm frontend compatibility. ✅



