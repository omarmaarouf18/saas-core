# Worklog: CONSOLE-ADMIN-1 — admin access is given on the server only

## Task and scope
- Task ID: CONSOLE-ADMIN-1, follows CONSOLE-TEAM-1 and the approval requests (ADR-0033)
- Allowed paths (lane from the task prompt): auth-service team and approval handlers, `shared/infra/docgen`, `docs`
- Agent branch: claude/console-admin-server-only, created from logic-exploitation

## Decisions taken
- Owner, 2026-12-26: no endpoint may create an admin; admins are made on the server only.
- Renewing another admin's token returned that token to the caller, which is the same access, so it is refused too.
- An admin still renews their own token from the console, and can still stop or demote another admin: neither gives anyone admin access.

## Changes per commit (message only — NO SHAs)
1. `fix(CONSOLE-ADMIN-1): give admin access on the server only`

## Verification
- `TestTeam_AdminIsServerOnly`: with one admin, with two, and with a waiting approval.
- `make check`.

## Not verified
- `tests/e2e` was not run: it needs the staging stack.

## Open questions
- None.
