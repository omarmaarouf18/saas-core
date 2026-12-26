# Worklog: SPLIT-JOBS — split jobs_handlers.go by domain

## Task and scope
- Task ID: SPLIT-JOBS
- Item IDs covered: issue #43
- Allowed paths: `services/user-service/internal/handlers/jobs_*.go`, the contract tests and docs that name the file
- Branch: claude/split-jobs-handlers, from logic-exploitation

## Decisions taken
- Pure move inside the same Go package: every declaration and comment is unchanged, only the imports of each
  file differ. No function was split, renamed or merged.
- `jobs_handlers.go` keeps booking (`TrackJob`). Reading, dispatch, location, negotiation, settlement,
  cancellation and notifications each have their own `jobs_*` file (list in `docs/APPLICATION_MAP.md`).
- The contract tests that parse one handler file now point at the new files. Their stale line numbers, and those
  in a chat-service comment, are gone.
- Old line references in ADRs, audits, changelogs and other worklogs are history and were left alone.

## Changes per commit (message only — NO SHAs)
1. `refactor(SPLIT-JOBS): split jobs_handlers.go by domain (#43)`

## Verification
- The sorted non-blank lines of the old file and of the eight new files, without package and import lines, are
  identical.
- `make check`: see the commit; `make commit` refuses without a passing one.

## Unverified
- `tests/e2e` was not run locally (staging stack).

## Follow-ups / out-of-lane findings
- `AI_CONTEXT.md` refactor backlog: item 3 is done, and the `CompleteJob` fallback in item 4 is now in
  `jobs_settlement_handlers.go` (owner folds this).
- `TrackJob` alone is about 640 lines. Splitting functions was out of scope.

## Open questions
- none
