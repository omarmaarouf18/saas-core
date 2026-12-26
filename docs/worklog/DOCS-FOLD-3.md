# Worklog: DOCS-FOLD-3 — changelog and AI_CONTEXT caught up to 2026-12-25 (issue #5)

## Task and scope
- Task ID: DOCS-FOLD-3
- Item IDs covered: issue #5
- Allowed paths: `docs/**`, `AI_CONTEXT.md`, `README.md`, `frontend/docs/CI_CD.md`. The issue is the owner's docs fold,
  so the shared docs are edited here.
- Branch: `claude/docs-fold-5`, created from `logic-exploitation` (short SHA `f89262d4`)

## Decisions taken
- The issue lists 17 worklogs. 41 were missing from the changelog by now, and all are folded.
- One entry per task, or per pair of tasks for the same change. The cited commit is the merge into
  `logic-exploitation`, except GO-1-26-12, which was part of another merge.
- "Known open items" keeps only what the code still shows. Items whose follow-up was never tracked were added.
- Maps texts are short and link to the ADR and API docs, because another task is changing the maps provider.
- Also fixed: the old website repository name and the retired deploy tokens in the CI and deployment docs, and the README
  list of app features, which named deleted screens.

## Changes per commit (message only — NO SHAs)
1. `docs(DOCS-FOLD-3): fold 41 worklogs and refresh AI_CONTEXT (#5)`

## Verification
- `make check`: see the pull request.
- Every worklog is named in `docs/changelog/`, every cited commit is in the branch history, and every
  relative link added here resolves. Old changelog entries still link to deleted screens.

## Unverified
- Statements about the weft repository and about production come from the worklogs and the production compose file.

## Follow-ups / out-of-lane findings
- `docs/frontend/ARCHITECTURE.md` still describes the screens deleted in 2.0.0.
- The troubleshooting table in `frontend/docs/CI_CD.md` is still written for the retired token.
- `infrastructure/.env.example` still says the test payment bypass is "refused when APP_ENV=production" (hot path).

## Open questions
- none
