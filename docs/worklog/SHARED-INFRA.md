# Worklog: SHARED-INFRA — shared pagination parsing and reviewer auth

## Task and scope
- Task ID: SHARED-INFRA
- Item IDs covered: issue #42, then issue #41 (one pull request each)
- Allowed paths: `services/*/internal/handlers/**`, `docs/worklog/SHARED-INFRA.md`
- Hot path: `shared/infra/**`, granted by the owner for these issues
- Branches: claude/shared-pagination, then claude/shared-reviewer-auth, from logic-exploitation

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
- #41: `shared/infra/reviewerauth` holds the call to `GET /auth/reviewer/verify` for user, chat and
  notification. auth-service is the other end of that call (its own store and rate limiter), so it shares only
  the internal token check and the header name.
- #41: chat and notification now forward `X-Console-Client-IP`, as user-service did. Without it, their
  reviewers shared one per-IP lockout in auth-service. Chat does not forward it for a token that arrives
  without the internal token (WebSocket, chat history, attachments).
- #41: status codes are kept. When auth-service gives no verdict, chat answers 503, user and notification
  401. One edge differs: a 200 from auth-service without a reviewer id is now refused by chat too.

## Changes per commit (message only — NO SHAs)
1. `refactor(SHARED-INFRA): one pagination parser for the list handlers (#42)`
2. `refactor(SHARED-INFRA): one reviewer verification client (#41)`

## Verification
- `TestParsePaginationParams`: pass.
- `TestAdminAudit_*` with the new overflow case: pass; the case fails on the old handler.
- `shared/infra/reviewerauth` tests: pass.
- `make check` (full scope): see the commits; `make commit` refuses without a passing one. The cloud container
  cannot reach `vuln.go.dev`, so the pinned `govulncheck` read the same database from its public bucket
  (`-db https://storage.googleapis.com/go-vulndb`).

## Unverified
- `tests/e2e` was not run locally (staging stack).

## Follow-ups / out-of-lane findings
- api-gateway's `/admin/version` handler has its own copy of the same call. It passes 429 on and falls back to
  the peer IP, and issue #41 does not list it, so it was left alone.
- user-service and notification-service could answer 503, as chat does, when auth-service is down.

## Open questions
- none
