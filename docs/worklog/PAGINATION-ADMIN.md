# Worklog: PAGINATION-ADMIN — Use shared pagination helper in admin payout and reconciliation handlers

## Task and scope
- Task ID: PAGINATION-ADMIN
- Item IDs covered: issue #42
- Allowed paths (lane from the task prompt):
  - `services/user-service/internal/handlers/admin_payout_handlers.go`
  - `services/user-service/internal/handlers/reconciliation_handlers.go`
  - `services/user-service/internal/handlers/admin_payout_test.go`
  - `services/user-service/internal/handlers/admin_reconciliation_test.go`
  - `docs/worklog/PAGINATION-ADMIN.md`
- Agent branch: agent/PAGINATION-ADMIN-payouts-reconciliation, created from logic-exploitation

## Decisions taken
- Used `handlerutil.ParsePaginationParams(r, 20, 100)` (not `ParsePaginationParamsClamped`) in both `AdminListPayouts` and `AdminGetReconciliationQueue` to preserve fallback to `limit=20` when `limit > 100`, matching `admin_services_handlers.go` and `admin_subscription_handlers.go`.
- Seeded one payout request in `TestAdminPayout_Pagination` and one reconciliation-pending job in `TestAdminReconciliation_Pagination` so page 1 returns 1 item while `page=9223372036854775807&limit=100` exercises non-overflowing skip and asserts 200 OK with an empty list (`len == 0`) and `total == 1`.

## Changes per commit (message only — NO SHAs)
1. `refactor(PAGINATION-ADMIN): payout and reconciliation lists use the shared pagination parser (#42)`

## Verification
- `make check` — PASS (scope `go=services/user-service contracts docs infra-tests docgen e2e`).
- `TestAdminPayout_Pagination`, `TestAdminReconciliation_Pagination` — PASS against local MongoDB, not skipped.
- The same tests on the old handlers: the huge `page` case fails with a 500 on both endpoints. That was a
  real bug (the offset overflowed); it is now an empty page. The other cases pass on both versions.

## Unverified
- none

## Follow-ups / out-of-lane findings
- PR 140 also edits `reconciliation_handlers.go`, in another function. This change applies cleanly on it.

## Open questions
- none
