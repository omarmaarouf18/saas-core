# Worklog: SEC-WEFT-BACKPORT — negative prices, one-time codes, email change, courier positions

## Task and scope
- Task ID: SEC-WEFT-BACKPORT
- Item IDs covered: four findings from the weft ports of user-service and auth-service (weft PR 184)
- Allowed paths: `services/user-service/**`, `services/auth-service/**`, `tests/e2e/**`, the email-change screen in `frontend/**`
- Agent branch: agent/SEC-WEFT-BACKPORT-wallet-otp-email-location, created from logic-exploitation

## Findings, confirmed in this code
1. `POST /users/jobs/track` without a courier (auto dispatch) stored any `proposed_price`. Accepting a
   negative one ran `LockEscrow` backwards. The **owner's** wallet is the one that moves (not the
   customer's): with -1,000,000 its withdrawable balance became +1,000,000. This needs a non-COD job, so
   `DIGITAL_PAYMENTS_ENABLED=true`. With COD no wallet moves, but the absurd price was still accepted.
2. `POST /auth/email-change/request` needed an access token only.
3. A correct password cleared the count of wrong one-time codes, and any success cleared an address's count.
4. `GET /users/employees/available` gave any customer the id, active job and exact position of the couriers
   of any tenant.

## Decisions taken
- Zero stays a valid wallet amount (free services); a proposed price of zero is refused.
- Customers keep the same JSON shape with `employee_id` empty; owners, employees and services are unchanged.
- The notice to the old address does not block the change; a failure is the security event `EMAIL_CHANGE_NOTICE_FAILED`.
- The address ceiling is 50 failures in a fixed 15-minute window, then a 15-minute lock. It lives in
  auth-service, so `shared/infra` is untouched.
- In the app, a 401 for a wrong password or code no longer refreshes the session and repeats the call: that
  counted one mistake twice. This is a shared change in `api_client.dart`.

## Changes per commit (message only — NO SHAs)
1. `fix(SEC-WEFT-BACKPORT): refuse bad amounts, protect codes, email change and courier positions`
2. `fix(SEC-WEFT-BACKPORT): app sends the current password when changing the email`

## Verification
- All tests of auth-service, user-service, shared/infra and tests/contracts: pass (Go toolchain pinned, Mongo 7, Redis 7).
- `gosec` on auth-service and user-service: no findings.
- The new user-service handler tests fail on the base commit and pass with the fix.
- Whole Flutter suite (1523 tests, goldens included) and `flutter analyze`: pass.

- `make check`: pass before each commit. The cloud container cannot reach `vuln.go.dev`, so the pinned
  `govulncheck` read the same database from its public bucket (`-db https://storage.googleapis.com/go-vulndb`).

## Unverified
- `tests/e2e` was edited and vetted, not run locally: it needs the staging stack (Release Gate E2E in GitHub Actions).
- The production `.env` value of `DIGITAL_PAYMENTS_ENABLED`: the compose file defaults it to `false`.
- The notice email through the real Resend API.

## Follow-ups / out-of-lane findings
- **Release order:** installed apps do not send `password`; changing the email answers 400 in them until
  they update. Nothing else in the app is affected.
- `docs/APPLICATION_MAP.md` descriptions of the two endpoints come from `shared/infra/docgen/generator.go`
  (hot path, not edited): mention the password and the approximate customer view.

## Open questions
- none
