# Worklog: FE-DEEPLINK-IDS — app rejects dot-segment deep links and sends `*_token` field names

## Task and scope
- Task ID: FE-DEEPLINK-IDS
- Item IDs covered: issue #33 (app part), issue #35
- Allowed paths: `frontend/lib/**`, `frontend/test/**`, this worklog
- Branch: `claude/fe-deeplink-ids`, created from `logic-exploitation` (c668033)

## Decisions taken
- **#33:** an announcement link whose id is `.` or contains `..` opens nothing, the same rule as the server's
  deep-link check. Single dots inside an id (`a.b`) stay valid.
- **#35:** only fields that carry a session token were renamed. The server reads every new name today:

  | Request | Before | Now |
  | :--- | :--- | :--- |
  | `GET /users/wallet`, `/users/ledger`, `/users/subscription`; `POST /users/wallet/deposit` | `tenant_id` | `tenant_token` |
  | `POST /users/subscription` | `tenant_id`, `requester_id` | `tenant_token`, `requester_token` |
  | `POST /users/jobs/track` | `user_id` | `user_token` |
  | `GET /users/ratings` | `user_id` | `user_token` |
  | `POST /users/jobs/rate` | `rated_by` | `rated_by_token` |
  | `GET /users/jobs/get`; `POST /users/jobs/cancel`, `/complete`, `/request-cancellation`, `/respond-cancellation`, `/location/update`; `POST /users/employee/jobs/{id}/accept`, `/decline` | `requester_id` | `requester_token` |
  | `GET /auth/audit-log`, `GET /auth/user/public-profile` | `requester_id` | `requester_token` |

- Fields that carry a real id keep their names: `owner_id` (signup, services), `tenant_id` in the audit log,
  `rated_user`, `job_id`, `service_id`.

## Changes per commit (message only — NO SHAs)
1. `fix(FE-DEEPLINK-IDS): reject dot segments in announcement deep-link ids`
2. `refactor(FE-DEEPLINK-IDS): send session tokens in *_token fields`

## Verification
- `make check` before each commit: PASS (dart format, composition gate, `flutter analyze`, the whole Flutter
  suite, docgen; plus `shared/infra` tests for the second commit).
- `test/providers/token_field_names_test.dart` sends each renamed request it covers and checks that the session
  token appears only in `*_token` fields.

## Unverified
- Not run on a device or against a live server; the server side was checked by reading the handlers.

## Follow-ups / out-of-lane findings
- The server can drop the legacy names only once installed apps older than this change are no longer supported
  (version gate, ADR-0018).
- `POST`/`PUT /users/services` accept `owner_id` as a token fallback; the app sends the raw owner id there and
  authenticates with the `Authorization` header, so dropping the fallback does not affect the app.

## Open questions
- none
