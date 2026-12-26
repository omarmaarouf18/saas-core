# Worklog: OAUTH-DOCS — one runbook for social sign-in

## Task and scope
- Task ID: OAUTH-DOCS
- Item IDs covered: issue #12, documentation
- Allowed paths: `docs/runbooks/`, `docs/DEPLOYMENT.md` (Step 9.5), `docs/README.md`, `frontend/docs/SOCIAL_SIGN_IN.md`
- Branch: claude/oauth-docs, created from logic-exploitation

## Decisions taken
- The overview is a runbook, because the reader is whoever continues the work. The server steps stay in DEPLOYMENT.md and the app steps in the frontend guide; each links to it.
- Client IDs, SHA-1 fingerprints, the Apple Team ID and key ID are written down: they are identifiers. Secrets are only named with their place.

## Changes per commit (message only — NO SHAs)
1. `docs: runbook for sign in with Google and Apple (#12)`

## Verification
- `make check` before the commit — PASS
- Flow, checks, stored fields and limits compared with the code; the list of Google clients and variables is what was set up on 2026-12-26

## Unverified
- The `FASTLANE_XCODEBUILD_SETTINGS_TIMEOUT` fix for TestFlight, marked as untested in the runbook

## Follow-ups / out-of-lane findings
- For the owner to fold in: `AI_CONTEXT.md` and `docs/frontend/STATUS.md` still say that Google sign-in is off and was never tried on a phone. It is on in production, and the owner signed in with it on Android (3.0.0+85).

## Open questions
- none
