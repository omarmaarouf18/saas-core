# Worklog: SHARED-INFRA — shared pagination parsing and reviewer auth

## Task and scope
- Task ID: SHARED-INFRA
- Item IDs covered: issue #42, then issue #41 (one pull request each)
- Allowed paths: `services/*/internal/handlers/**`, `docs/worklog/SHARED-INFRA.md`
- Hot path: `shared/infra/**`, granted by the owner for these issues
- Branch: claude/shared-pagination, created from logic-exploitation

## Decisions taken
- #42: `handlerutil.ParsePaginationParams(r, defaultLimit, maxLimit)` returns page and limit. No skip: the
  stores already compute it, and no handler needs it.
- #42: seven handlers answer a `limit` above 100 with 20 (documented in `docs/api/ADMIN_API.md`, asserted by
  tests); `GET /auth/accounts` and `GET /admin/notifications/sends` answer it with 100. Both behaviours are
  kept, the second through `ParsePaginationParamsClamped`.
- #42: page is capped so that `page * limit` cannot overflow. Before this, `GET /admin/audit` with a huge
  `page` got past its 1000-row check and panicked on a negative slice index.
- #42: not converted, because their rules differ: `/internal/admin-audit` (400 on a bad limit), cursor or
  offset lists, chat and notification history (limit only), and the internal audience lookup (body fields).

## Changes per commit (message only — NO SHAs)
1. `refactor(SHARED-INFRA): one pagination parser for the list handlers (#42)`

## Verification
- `TestParsePaginationParams`: pass.
- `TestAdminAudit_*` with the new overflow case: pass; the case fails on the old handler.
- `make check` (full scope): see the commit; `make commit` refuses without a passing one. The cloud container
  cannot reach `vuln.go.dev`, so the pinned `govulncheck` read the same database from its public bucket
  (`-db https://storage.googleapis.com/go-vulndb`).

## Unverified
- `tests/e2e` was not run locally (staging stack).

## Follow-ups / out-of-lane findings
- none

## Open questions
- none
