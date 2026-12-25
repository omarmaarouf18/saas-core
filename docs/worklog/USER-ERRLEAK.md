# Worklog: USER-ERRLEAK — keep internal error text out of client responses

## Task and scope
- Task ID: USER-ERRLEAK
- Item IDs covered: issue #10
- Allowed paths: `services/user-service/internal/handlers/**`, one line and one test in `services/auth-service/internal/handlers/**`
- Agent branch: claude/user-errleak, created from logic-exploitation

## Decisions taken
- Every body that carried `err.Error()` now has a fixed message, a stable `code` and a `request_id`; the full
  error is logged. Statuses are unchanged, except the payout case below.
- `role mismatch` keeps that text and gains the code `role_mismatch`. The token's role and the list of allowed
  roles are only logged. This replaces the A3 decision to keep the full text.
- Rejecting a payout whose wallet is missing answers 500 instead of 409: the store text contains "not found",
  so an internal failure was reported as a conflict, with the tenant id.
- A payout above the balance answers `insufficient_balance` without the amounts.
- `invalid_schedule` keeps the validator's message, which is written for the owner. A test scans the
  user-service handlers and allows only this one.
- chat-service `admin_tickets.go` was checked again: all its error bodies are already sanitized.

## Changes per commit (message only — NO SHAs)
1. `fix(USER-ERRLEAK): keep store and token error text out of client responses`

## Verification
- see the pull request

## Unverified
- `tests/e2e` was not run locally (Release Gate E2E in GitHub Actions). It asserts on none of the changed texts.
- The reviewer console (separate repo) was not checked for code that matches the old conflict texts.

## Follow-ups / out-of-lane findings
- Handlers still classify store errors by substring; sentinel errors in the store would be safer.

## Open questions
- none
