# Worklog: AUDIT-LOG-PAGES — pagination for GET /auth/audit-log

## Task and scope
- Task ID: AUDIT-LOG-PAGES
- Item IDs covered: issue #21
- Allowed paths: `services/auth-service/**`, `docs/worklog/AUDIT-LOG-PAGES.md`
- Branch: claude/audit-log-pagination, created from logic-exploitation

## Decisions taken
- `limit` (default 50, maximum 200) and an opaque `cursor`. A cursor, not page numbers: new entries arrive
  at the top, and page numbers would then repeat or skip rows.
- The response keeps `count` and `entries` and adds `has_more` and `next_cursor`.
- A request with neither `limit` nor `cursor` gets the newest 1000 entries. Installed apps send neither and
  have no way to ask for older entries, so a small default would hide history from them.
- A cursor the server did not issue answers 400. A database failure now answers 500; it used to answer 200
  with an empty list, which a paging client would read as the end of the log.
- New index on `audit_log`: `tenant_id, timestamp desc, _id desc`, created at service start.

## Changes per commit (message only — NO SHAs)
1. `fix(AUDIT-LOG-PAGES): paginate GET /auth/audit-log (#21)`

## Verification
- `TestGetAuditLog_Pagination` and `TestAuditLogLimit`: pass (Mongo 7).
- All auth-service tests: pass.
- `make check`: see the commit; `make commit` refuses without a passing one.

## Unverified
- `tests/e2e` was not run locally (staging stack). `contract_auth_test.go` already calls the endpoint with
  `page=1&limit=10` and reads only `count` and `entries`, so it needs no change.

## Follow-ups / out-of-lane findings
- App: the owner activity log has no "load more" yet. It should send `limit` and follow `next_cursor`. It
  waits for the frontend task that is running now.
- The endpoint text in `docs/APPLICATION_MAP.md` comes from `shared/infra/docgen/generator.go` (hot path,
  not edited): mention `limit` and `cursor`.
- The shared `ParsePaginationParams` (#42) is not part of this change.
- The reviewer console reads `/admin/audit`, which was already paginated, so it is not affected.

## Open questions
- none
