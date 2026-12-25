# Worklog: AUTH-TEST-MONGO — one MongoDB rule for the auth-service tests

## Task and scope
- Task ID: AUTH-TEST-MONGO
- Item IDs covered: GitHub issue #39
- Allowed paths: `services/auth-service/**/*_test.go`, `services/auth-service/internal/testmongo/**`,
  `docs/worklog/AUTH-TEST-MONGO.md`
- Agent branch: `claude/auth-test-mongo` (cloud session), created from logic-exploitation

## Decisions taken
- `testmongo.URI` is the only place that picks the database address for auth-service tests.
  - `MONGO_URI` set: it must work, otherwise the test fails. CI and the local gate both set it, so they can no
    longer pass with these tests skipped.
  - `MONGO_URI` unset: try local MongoDB without credentials, then with the local dev stack credentials. Skip only
    if neither works.
- The address is checked with a command that needs authentication. A ping succeeds without credentials, which is
  why the store tests reached index creation and then skipped.
- The issue names `setupTestStore`; the same gap existed in the email change, profile, reviewer rate limit,
  approve-kyc and onboard-reviewer tests, so all of them use the helper.
- An error while opening the store is now a failure, not a skip. The time allowed for it is 10 seconds everywhere.
- `TestOnboardReviewerIntegration` now drops its database, because it really runs on developer machines.

## Changes per commit (message only — NO SHAs)
1. `test(AUTH-TEST-MONGO): stop auth-service tests from skipping silently (#39)`

## Verification
- Local MongoDB with authentication, `MONGO_URI` unset, `go test -v ./...` in auth-service: 19 tests skipped
  before, 0 after, all packages pass.
- MongoDB without authentication and `MONGO_URI` set (as in CI): 0 skipped, all packages pass.
- MongoDB stopped, `MONGO_URI` unset: the store and cmd tests skip with the reason.
- MongoDB stopped, `MONGO_URI` set: the store test fails.
- `make check` — PASS before the commit, with MongoDB 7 and Redis running. The cloud container cannot reach
  `vuln.go.dev`, so the pinned `govulncheck` read the same database from its public bucket
  (`-db https://storage.googleapis.com/go-vulndb`).

## Unverified
- none

## Follow-ups / out-of-lane findings
- Other services choose their test database address in each test file, with a mix of skip and fail.

## Open questions
- none
