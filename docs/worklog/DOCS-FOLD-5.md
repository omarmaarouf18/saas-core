# Worklog: DOCS-FOLD-5 — shared docs up to 2026-12-29

## Task and scope
- Task ID: DOCS-FOLD-5
- Item IDs covered: none (owner request, 2026-12-29: update all the documentation)
- Allowed paths: `docs/**`, `AI_CONTEXT.md`, `README.md`, `frontend/docs/**`. The owner asked for the shared docs
  themselves, so the changelog, `AI_CONTEXT.md` and `STATUS.md` are edited here and not folded later.
- Branch: `claude/project-thread-gicpxy`, from `logic-exploitation`

## Decisions taken
- The 33 worklogs that no changelog file named are folded into 31 entries: CHAT-WEFT-UPGRADE with CHAT-WEFT-ROLES, and
  SOCIAL-ROLE-BY-APP with EMPLOYEES-NO-GOOGLE.
- The console sign-in with an authenticator app (#125) stays described as merged and not released.
- ADR-0030 got one sentence about what changed since; no other ADR was touched.
- `frontend/docs` is part of the change, so the merge to `main` starts the mobile sync and a new build of the apps.

## Changes per commit (message only — NO SHAs)
1. `docs(DOCS-FOLD-5): fold the 33 worklogs missing from the changelog`
2. `docs(DOCS-FOLD-5): bring AI_CONTEXT and the app status up to date`
3. `docs(DOCS-FOLD-5): correct the guides that no longer match the code`

## Verification
- Every cited commit is an ancestor of `logic-exploitation`, and its subject was compared with the entry.
- Every worklog is named in a changelog file, except this one.
- Relative links in the changed files: no new broken one. Old changelog entries still link to screens deleted in 2.0.0.
- `make check` before each commit.

## Unverified
- The production VM: which MongoDB users, tokens and monitor version it has. `DEPLOY_STATUS_TOKEN` in GitLab is described,
  not checked.

## Follow-ups / out-of-lane findings
- `kyc-reviewer-console` has no name for the `cash_review` flag.

## Open questions
- none
