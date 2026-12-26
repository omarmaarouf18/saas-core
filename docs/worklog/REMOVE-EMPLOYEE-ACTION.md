# Worklog: REMOVE-EMPLOYEE-ACTION — employees no longer write to the activity log

## Task and scope
- Task ID: REMOVE-EMPLOYEE-ACTION
- Item IDs covered: BE-09 (#15). The owner chose option A: remove the endpoint.
- Branch: `claude/remove-employee-action`, from `logic-exploitation`

## What was wrong
- `POST /auth/employee/action` let any active employee of an approved owner
  append any text (up to 255 characters) to the owner's activity log. The text
  could copy a system code such as `ACCOUNT_SUSPENDED`, which the app shows with
  the same label as a real one.

## What changed
- auth-service: the route and `SimulateEmployeeAction` are gone. The path now
  answers 404.
- App: `EmployeeJobsProvider.simulateAction` is gone. No screen called it, and
  the console has no reference to the endpoint.
- The activity log keeps its other entries, all written by the server: KYC
  reviewed, account suspended, account reactivated.

## Decisions taken
- Entries that employees already wrote are kept, and the app still shows them.
- `docs/audit/REBASELINE-2026-10.md`, `docs/history/**` and older worklogs are
  dated records and were left as they are. In `docs/qa/QA-COVERAGE.md` the two
  rows are marked as removed and the numbering and baseline counts are kept.

## Tests
- Removed with the handler: its own tests, including
  `TestVerifyEmployeeAssignment_SuspendedChecks`, which only called this handler,
  and the endpoint's e2e contract step.
- Added to `TestAuth_RegisterRoutes`: the route must stay unregistered.

## Unverified
- The staging e2e contract suite was compiled, not run locally. It runs in the
  Release Gate.

## Follow-ups / out-of-lane findings
- For the owner's fold: drop the BE-09 (#15) bullet from `AI_CONTEXT.md` and the
  "Employee Action Simulator" line from `docs/frontend/STATUS.md`.

## Open questions
- none
