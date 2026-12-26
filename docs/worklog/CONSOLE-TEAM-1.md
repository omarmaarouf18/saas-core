# Worklog: CONSOLE-TEAM-1 — manage console staff from the console

## Task and scope
- Task ID: CONSOLE-TEAM-1, follows CONSOLE-LEVELS-1 (ADR-0033)
- Allowed paths (lane from the task prompt): auth-service reviewer code and `cmd/onboard-reviewer`, `shared/infra/jwtutil`, `shared/infra/docgen`, `docs`
- Agent branch: claude/console-team, created from claude/console-staff-levels

## Decisions taken
- Owner, 2026-12-25: admins add, stop, re-level and renew tokens from the console; tokens expire after 90 days.
- A token without an issue date starts its 90 days at its first use, so the deploy locks nobody out.
- Renewing a stopped member's token is how they come back; the token from before the stop never works again.
- Giving someone admin access needs `confirm_id`. A second admin's approval replaces it once approval requests exist.
- An expired or stopped token does not count toward the shared lockout.
- `jwtutil.DisconnectUser` closes a reviewer's open chats. `RevokeAllUserTokens` would also cut their new ones for eight days.

## Changes per commit (message only — NO SHAs)
1. `feat(CONSOLE-TEAM-1): manage console staff and expire their tokens`

## Verification
- `admin_team_test.go`, `TestChangeRoleAndPrint`, `TestDisconnectUser`.
- `make check`.

## Not verified
- `tests/e2e` was not run: it needs the staging stack.

## Open questions
- None.
