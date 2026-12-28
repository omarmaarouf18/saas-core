# Worklog: CONSOLE-OVERVIEW-1 — figures that say something on the console overview

## Task and scope
- Task ID: CONSOLE-OVERVIEW-1, follows CONSOLE-PROFILES-1
- Allowed paths (lane from the task prompt): the overview endpoints of auth, user and chat services, `shared/infra/docgen`, `docs/api/ADMIN_API.md`
- Agent branch: claude/console-overview, created from claude/console-profiles

## Decisions taken
- Owner, 2026-12-26: the overview shows rates, calculations and important information, not only counts. The choice of figures is a proposal the owner is reviewing.
- A new endpoint, because the console asks for `/admin/overview` often to refresh its counters.
- Two rolling periods of seven days, so that a day that has just begun does not make the week look bad.
- The services send counts; the console works out the rates.
- The value of the delivered jobs needs `money.view`.
- `jobs` has a new index on `created_at`, which every period query uses.

## Changes per commit (message only — NO SHAs)
1. `feat(CONSOLE-OVERVIEW-1): compare the last two weeks for the console overview`

## Verification
- `admin_trends_test.go`, `auth_overview_test.go`, `chat_overview_test.go`, and the route matrix in `reviewer_roles_test.go`.
- `make check`.

## Not verified
- `tests/e2e` was not run: it needs the staging stack.

## Open questions
- Production runs the weft chat, which needs the same ticket figures. Until then the console shows them as unavailable.

## Follow-up: a test that failed at random
- `TestChat_GetInternalOverviewStats` read the figures in the millisecond in which it had just resolved a ticket. MongoDB keeps milliseconds and the period ends before the read, so the ticket was not counted. The test now waits two milliseconds. The service is unchanged.
- Seen twice in GitHub CI; 850 local runs did not reproduce it, and 1500 with the fix passed.
