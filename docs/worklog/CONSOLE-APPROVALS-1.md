# Worklog: CONSOLE-APPROVALS-1 — approval requests and a second admin

## Task and scope
- Task ID: CONSOLE-APPROVALS-1, follows CONSOLE-TRANSFER-1 (ADR-0033)
- Allowed paths: auth-service reviewer code, the admin send in notification-service, the version policy in api-gateway, `shared/infra/reviewerauth`, `shared/infra/docgen`, `docs`
- Agent branch: claude/console-approvals, created from claude/console-transfer

## Decisions taken
- Owner, 2026-12-25: support can ask management for higher actions; a notification to everyone, a forced app version and a promotion to admin take two admins, once there are two.
- Adding an admin and renewing another admin's token count as giving admin access. Otherwise one admin could get a second admin's token and approve their own requests.
- A manager approves by doing the action with their own token, so no service has to trust a stored request.
- Loosening the version policy needs one admin.

## Changes per commit (message only — NO SHAs)
1. `feat(CONSOLE-APPROVALS-1): approval requests and a second admin`

## Verification
- `TestApprovals_*`, `TestRequireSecondAdmin`, `TestReviewerVersionConfigHandler_SecondAdmin`, "Everyone waits for a second admin".
- `make check`.

## Not verified
- `tests/e2e` was not run: it needs the staging stack.

## Open questions
- None.
