# Worklog: CONSOLE-LEVELS-1 — console staff levels on the server

## Task and scope
- Task ID: CONSOLE-LEVELS-1
- Item IDs covered: #16 (payout account details)
- Allowed paths (lane from the task prompt): reviewer and admin endpoints of the five services, `shared/infra/reviewerauth`, `shared/infra/handlerutil`, `shared/infra/docgen`, `tools/paritycheck`, `tests/e2e`, `docs`
- Agent branch: claude/console-staff-levels, created from logic-exploitation

## Decisions taken
- Owner, 2026-12-25: three cumulative levels (support, manager, admin) with the permission table in ADR-0033.
- A reviewer without a level counts as support.
- Payout account details are masked for admins too until they ask to reveal them.
- A notification dry run needs the same level as the real send.

## Changes per commit (message only — NO SHAs)
1. `feat(CONSOLE-LEVELS-1): enforce console staff levels on the server`

## Verification
- Level tests per route: `reviewer_roles_test.go` in auth, user, chat and notification-service, `TestReviewerVersionConfigHandler_AdminOnly` in the gateway.
- `make check`.

## Not verified
- `tests/e2e` was compiled and vetted, not run: it needs the staging stack (Release Gate E2E).
- The auth-service image with `/bin/onboard-reviewer` was not built here (no Docker daemon).
- The `mongosh` command in `docs/DEPLOYMENT.md` was not run.

## Open questions
- None. Before the release: set the owner's level, and deploy a console that sends the activation reason (`docs/DEPLOYMENT.md`, "Console staff levels").
- Production chat is the weft port; it needs the same ticket rules in its own repo.
