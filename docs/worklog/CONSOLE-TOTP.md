# Worklog: CONSOLE-TOTP — Console sign-in with an authenticator app

## Task and scope
- Task ID: CONSOLE-TOTP
- Item IDs covered: issue #125
- Allowed paths (lane from the task prompt): `services/auth-service/**`, `tests/e2e/**`, `docs/**` except the shared docs. The console side is a branch of the same name in `kyc-reviewer-console`
- Agent branch: agent/CONSOLE-TOTP-console-authenticator, created from main

## Decisions taken
- Owner: the code of the app comes first, then the token of the same person; the page asks for no name.
- Owner: standard TOTP, so any authenticator app works.
- Owner: the console serves nothing but its sign-in page before that.
- A token is exchanged for a session of at most 12 hours, so it does not travel with every request.
- An admin's app is registered on the server only, their own renewal included.
- Tokens from before this change keep working alone until renewed, so the release locks nobody out.
- The shared username and password in Caddy stay for now. They come off as a change of their own, after everyone has signed in with a code.

## Changes per commit (message only — NO SHAs)
1. `feat(auth): sign in to the console with an authenticator app and the token`

## Verification
- `make check` — PASS
- `infrastructure/deploy/monitor/test/hostcheck-local.sh` — PASS, with the new section 19
- `TestConsoleGate_*` in `tests/e2e` — PASS with the race detector, without a stack
- `TestSecurity_ReviewerRateLimitBypass` and the seven console parts of `TestContract_AuthService` — PASS against this auth-service and the new console, both run locally with their own MongoDB and Redis
- A second review of the sign-in endpoints and the console's gate, with real services: no way around it was found

## Unverified
- The whole e2e suite against a full stack with both new images
- A sign-in on production, which needs the release

## Follow-ups / out-of-lane findings
- Take the shared username and password out of the Caddyfile after everyone has signed in with a code (`docs/DEPLOYMENT.md`, "Turning on sign-in with an authenticator app").

## Open questions
- Renewing a token every 90 days also makes a new QR code. Should a renewal keep the app that is registered and change the token only?
