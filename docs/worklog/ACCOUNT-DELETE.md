# Worklog: ACCOUNT-DELETE — in-app account deletion, server part (issue #61)

## Task and scope
- Task ID: ACCOUNT-DELETE
- Item IDs covered: issue #61, server part only. The app part and the public web page follow.
- Allowed paths (lane from the task prompt): the issue names no paths. Touched: `services/{auth,user,chat,notification}-service/**`,
  `tests/e2e/account_delete_test.go`, `docs/APPLICATION_MAP.md` (generated), and the hot path
  `shared/infra/docgen/generator.go` (5 rows in `KnownEndpoints`, nothing else).
- Agent branch: `claude/account-delete`, created from `logic-exploitation` (base `c668033d`).

## Decisions taken
- The owner chose: close the account at once, erase it after 30 days, and bring it back if the user signs in
  before that.
- While closed: every session ends, pushes stop, the owner's services cannot be seen or booked, couriers leave the
  map, and an owner's staff cannot sign in. The email and phone stay taken.
- With 2FA on, only the code brings the account back; the password alone does not.
- auth-service erases due accounts at start and then hourly. A failed erase is tried again on the next run.
- Deleted: the user record, KYC/KYE files, chat messages, support tickets with both sides and their attachments,
  notifications, courier locations, ratings received, the owner's services.
- Kept as business records with the personal fields removed: jobs (coordinates rounded to about 1 km), ledger,
  wallets, subscriptions, payouts, and the stars the user gave to others.
- An owner's staff accounts are deleted with the owner.
- Refused with 409 `account_deletion_blocked` while there are open jobs (`open_jobs`), money in the wallet
  (`wallet_balance`) or an unsettled payout (`pending_payout`). Checked before any session is revoked.
- Re-authentication is by password. Every account has one, so there is no separate code flow.
- No transaction spans the services: the user record is deleted last and every step can be repeated.

## API contract for the app
`DELETE /auth/user` with `{"password":"..."}`:

| Status | Meaning |
|---|---|
| 200 `{"status":"scheduled","delete_after":"<RFC 3339>"}` | Closed. Every session is revoked: clear local data. |
| 400 | Password missing or bad JSON. |
| 401 `"invalid password"` | Wrong password. Other 401 answers: no valid session. |
| 409 `account_deletion_blocked` | `blockers: [{"code","count"}]`. The session stays valid. |
| 429 | Too many wrong passwords. |
| 503 | A step failed. Retry, signing in again if the session is gone. |

A sign-in that brought the account back answers `"account_restored": true` beside the token
(`POST /auth/login` without 2FA, `POST /auth/verify-otp` with it).

## Changes per commit (message only — NO SHAs)
1. `feat(auth): let users delete their own account (server part of #61)`

## Verification
- `go vet ./...` and `go test ./...` for the four services and the api-gateway, real MongoDB and Redis — PASS
- `tests/contracts` — PASS
- `TestE2E_AccountDelete` against the five real services running locally over mTLS (no Docker, no Caddy) — PASS
- The purge against the same running services, with `delete_after` moved to the past — PASS
- `make check` — see the pull request

## Unverified
- The Docker staging stack with Caddy (Release Gate E2E) was not run.
- Erasing a very large account was not measured (40 s limit for one account).

## Follow-ups / out-of-lane findings
- chat-service ignores `CHAT_MONGO_DATABASE` and uses `MONGO_INITDB_DATABASE`. The e2e cleanup looks in
  `staging_chat_db`, so it never removes chat data.
- A service hidden by moderation can still be booked by its ID: booking does not check `is_hidden`.
- Free-text cancellation reasons in the job history and `audit_log` rows (by account ID) are kept.
- Off-host backups still hold deleted data until they expire (up to 30 days). The public page must say so.
- A suspended or frozen user cannot sign in, so cannot delete in the app. The public page has to cover them.

## Open questions
- None for the app part. The owner set the public page and its support email aside for now.

---

# App part

## Scope
- Branch: `claude/account-delete-app`, from `logic-exploitation` (base `38650a2d`). Touched: `frontend/**` and this file.

## Decisions taken
- Account > Security has a "Delete account" row for all three roles. It opens a page that says what happens, and the
  password on that page is the confirmation. Owners also read what happens to their services and staff.
- The app clears the phone itself after a 200. It does not call `/auth/logout`: that session is already revoked.
- A wrong password is shown on the field and sent once (no token refresh). If the session is really gone, the app goes
  to the sign-in page.
- Each 409 blocker has its own text. An unknown code gets a general one, so new codes do not break old apps.
- A sign-in that brought the account back says so once.
- `ApiClient.delete` takes a JSON body, and `ApiClientException` carries the decoded error body.

## Verification (app part)
- `make check` (format, analyze, the whole Flutter suite): see the pull request. New tests cover the provider, the
  page, both sign-in ways, and Arabic and English screenshots.

## Unverified (app part)
- Not run on a phone or against a live server. The requests were tested with a fake HTTP server.

## Follow-ups (app part)
- The text for `wallet_balance` says "withdraw or contact support", but withdrawals are still off (cash only), so for
  now support has to settle it.
- The public deletion page is still missing, so issue #61 stays open.
