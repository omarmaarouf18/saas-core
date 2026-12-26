# Worklog: DOCS-FOLD-4 — changelog and AI_CONTEXT caught up to 2026-12-26

## Task and scope
- Task ID: DOCS-FOLD-4
- Item IDs covered: none (owner request: update the documentation before the release)
- Allowed paths: `docs/**`, `AI_CONTEXT.md`, `README.md`, `frontend/docs/CI_CD.md`
- Branch: `claude/docs-refresh`, created from `logic-exploitation`

## Decisions taken
- Folded the worklogs missing from the changelog. The cited commit is the merge into `logic-exploitation`.
- `docs/frontend/ARCHITECTURE.md` still described the screens deleted in 2.0.0, so it was rewritten from the code. File
  lists stay in `docs/frontend/STATUS.md`, which a check compares with the code.
- The README runbooks for subscriptions and reviewers now start with the console. The database steps stay as a fallback.
- The history entries in `docs/frontend/STATUS.md` were left alone, except for features that are gone.

## Verification
- `make check`: see the pull request.
- Every worklog is named in `docs/changelog/`, and every relative link added here resolves.

## Unverified
- Statements about the console and weft come from their repositories on 2026-12-26, not from production.

## Follow-ups / out-of-lane findings
- none

## Open questions
- none
