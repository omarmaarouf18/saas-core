# Worklog: CONSOLE-CODE-ONLY — A token alone no longer opens the console

## Task and scope
- Task ID: CONSOLE-CODE-ONLY
- Item IDs covered: none (follow-up of issue #125)
- Allowed paths (lane from the task prompt): `services/auth-service/**`, `tests/e2e/**`, `docs/**` except the shared docs, and the `/admin/login` entry in `shared/infra/docgen/generator.go`. The console side is a branch of the same name in `kyc-reviewer-console`.
- Agent branch: agent/CONSOLE-CODE-ONLY-no-token-only-sign-in, created from logic-exploitation

## Decisions taken
- Owner, 2026-12-30: signing in without the authenticator app is removed.
- The old token was accepted on every reviewer endpoint and by the chat, not only on the sign-in page, so it is refused everywhere: only a session from the two sign-in steps works.
- Someone without an app counts as `unregistered`. An admin gives them a new token and registers their app.
- Making someone an admin on the server always gives them a new token and app.
- Only the old bare-token path cleared the count of wrong attempts for an address. A session never did, so now nothing does: three wrong tokens in the window lock the address even if someone behind it is signed in. The test says so.
- `GET /admin/login` is gone. The console of today treats its absence as "do not offer the token alone", so either side can be released first.

## Changes per commit (message only — NO SHAs)
1. `feat(auth): a token alone no longer opens anything`

## Verification
- `make check` — PASS
- `TestConsoleGate_*` in `tests/e2e` — PASS, without a stack
- This auth-service with the new console, run locally with their own MongoDB and Redis: the two-step sign-in works, and a bare token, old or new, is refused on `/api/me` and on the token step — PASS

## Unverified
- The whole e2e suite against a full stack; its seeded reviewers now have a registered app and a session
- Production, which needs the release

## Follow-ups / out-of-lane findings
- The shared password in Caddy comes off in CONSOLE-NO-BASIC, after this is live.

## Open questions
- none
