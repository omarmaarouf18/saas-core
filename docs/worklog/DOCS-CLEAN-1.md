# Worklog: DOCS-CLEAN-1 — remove duplicates and dead steps from the docs, keep the history

## Task and scope
- Task ID: DOCS-CLEAN-1
- Item IDs covered: none (owner request, 2026-12-29: remove what is repeated, old steps that no longer work and useless
  files; the order in which things were done must stay readable)
- Allowed paths: `docs/**`, `design/**`, `AI_CONTEXT.md`, `README.md`, `DESIGN.md`
- Branch: `claude/project-thread-s728f5`, created from `logic-exploitation` (`4e35e0b3`)

## Decisions taken
- Kept whole: every changelog, ADR and worklog, `docs/history/`, and the full copy of the old `AI_CONTEXT.md`.
- Everything deleted here can be read at `4e35e0b3`: `git show 4e35e0b3:<path>`.
- Deleted (7 documents and one folder):
  - `docs/history/ai-context-archive-2026-09.md`: every line of it, except its own headings, is in `AI_CONTEXT-full-2026-09.md`.
  - `docs/frontend/DESIGN_SYSTEM.md`: a pointer to `docs/design/DESIGN_SYSTEM.md`.
  - `docs/CLEANUP_INVENTORY.md`: proposals, carried out in CLN-02.
  - `docs/frontend/BRAND_IDENTITY.md`: the brand before Waddify.
  - `docs/frontend/DESTINATION_ADDRESS_PROPOSAL.md`: decided in ADR-0028 and ADR-0032.
  - `docs/frontend/LOCALIZATION_AUDIT.md`: a table of screens deleted in 2.0.0.
  - `docs/RELEASE-GATE.md`: its gate table and rules are now `RELEASE.md` section 7.
  - `design/stitch-export/`: mockups of the screens deleted in 2.0.0. The approved mockups are in `docs/design/redesign-a/`.
- Moved to `docs/history/`: four frontend audits, the 2026-10 re-baseline, the 2026-10 vulnerability triage, and the
  phases and passes of `docs/frontend/STATUS.md` (word for word, in `history/frontend/STATUS-PHASES.md`).
- `docs/frontend/UI_UX_AUDIT_2026-09.md` was kept as current by an owner decision of 2026-10-15, for its open questions
  Q1–Q11. They are about screens deleted in 2.0.0, so it moved with the rest.
- `DESIGN.md` and `docs/runbooks/OPS-HARDEN-cutover.md` became short files instead of being deleted: a test in
  `shared/infra/docgen` opens the first, and comments in `Caddyfile` and `docker-compose.prod.yml` name the second.
- The manual deploy and rollback commands are only in `DEPLOYMENT.md` sections 7.3 and 7.4. Other documents link there.
- The owner asked for this cleanup, so `AI_CONTEXT.md` and `STATUS.md` are edited here and not folded later. No changelog
  file is touched.

## Changes per commit (message only — NO SHAs)
1. `docs(DOCS-CLEAN-1): remove duplicates, move finished audits to docs/history`
2. `docs(DOCS-CLEAN-1): one place for the release steps and one for rollback`
3. `docs(DOCS-CLEAN-1): correct what no longer matches production`
4. `chore(DOCS-CLEAN-1): remove the mockups of the screens deleted in 2.0.0`

## Verification
- `make check` before each commit — PASS (docs scope for 1 to 3, full for 4)
- Every relative link in every Markdown file, before and after: no new broken link outside `docs/history/`
- Every line of the old `STATUS.md` is in the new one or in `STATUS-PHASES.md`, except three introductions that were
  reworded
- A trial merge with the open pull requests 140 and 141 has no conflict
- The rollback command was tried in a copy of `saas-core-deploy` on 2026-12-26

## Unverified
- none

## Follow-ups / out-of-lane findings
- Step 2 of the manual rollback in `DEPLOYMENT.md` 7.4 (`HEAD~1` on the VM) has the weakness that step 1 had: the last
  commit may not be a release. Pull request 141 replaces it.
- `docs/CI_CD_AND_HOOKS.md` section 3 repeats the deploy steps of `DEPLOYMENT.md` 7.1. Left alone because pull request 141
  edits both.
- The test for `DESIGN.md` in `shared/infra/docgen` checks nothing any more; removing it would let the file go too.

## Open questions
- none
