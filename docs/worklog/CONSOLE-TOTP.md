# Worklog: CONSOLE-TOTP — Console sign-in with an authenticator app

## Task and scope
- Task ID: CONSOLE-TOTP
- Item IDs covered: issue #125
- Allowed paths (lane from the task prompt): `services/auth-service/**`, `tests/e2e/**`, `docs/**` except the shared docs. The owner also allowed `shared/infra/docgen/generator.go` (route descriptions) and `infrastructure/deploy/monitor/**` (the alert, with its test). The console side is a branch of the same name in `kyc-reviewer-console`
- Agent branch: agent/CONSOLE-TOTP-console-authenticator, created from main

## Decisions taken
- Owner: the code of the app comes first, then the token of the same person; the page asks for no name.
- Owner: standard TOTP, so any authenticator app works.
- Owner: the console serves nothing but its sign-in page before that.
- A token is exchanged for a session of at most 12 hours, so it does not travel with every request.
- An admin's app is registered on the server only, their own renewal included.
- Tokens from before this change keep working alone until renewed, so the release locks nobody out.
- Owner: a renewed token always comes with a new QR code, which the member scans again.
- The shared username and password in Caddy stay for now. They come off as a change of their own, after everyone has signed in with a code.

## Changes per commit (message only — NO SHAs)
1. `feat(auth): sign in to the console with an authenticator app and the token`
2. `docs(auth): the server step for the sign-in alert, and what was tested`

## Verification
- `make check` — PASS
- `infrastructure/deploy/monitor/test/hostcheck-local.sh` — PASS, with the new section 19
- `TestConsoleGate_*` in `tests/e2e` — PASS with the race detector, without a stack
- `TestSecurity_ReviewerRateLimitBypass` and the seven console parts of `TestContract_AuthService` — PASS against this auth-service and the new console, both run locally with their own MongoDB and Redis
- The auth-service and console images together, with weft's chat image, on a local network: enrolment on the server and from the team page, both sign-in steps, sign-out, and the chat, which opens with a session and closes when the member is stopped — PASS
- A second review of this branch and of the console, with real services: no security findings are open

## Unverified
- The whole e2e suite against a full stack with both new images
- A sign-in on production, which needs the release
- A real authenticator app on a phone; the QR code was read by a separate decoder only

## Follow-ups / out-of-lane findings
- The monitor has to be installed again on the server for the new alert (`docs/DEPLOYMENT.md`, same section).
- Take the shared username and password out of the Caddyfile after everyone has signed in with a code (`docs/DEPLOYMENT.md`, "Turning on sign-in with an authenticator app").
- Signing out does not close a chat that is already open on the server; the console closes it in the browser. A stop or a renewal does close it. Only a copied session is affected, until its owner is stopped or renewed.
  To close it, in auth-service and weft together: `/auth/reviewer/verify` also answers a session id that is not a secret and the end of the session, weft keeps that id on the connection and closes it at that time, and sign-out publishes `SESSION_REVOKED` with it. Not `ACCOUNT_SUSPENDED`: that would close the person's other tabs too.

## Open questions
- none
