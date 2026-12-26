# Worklog: DOCS-AUDIT-1 — documentation checked against the code

## Task and scope
- Task ID: DOCS-AUDIT-1
- Item IDs covered: none (owner request: review the documentation)
- Allowed paths: `docs/**`, `README.md`, `DESIGN.md`, `frontend/**/*.md`. Not touched: `AI_CONTEXT.md`, `docs/changelog/**`,
  `docs/frontend/STATUS.md`, and the two files other tasks own (`docs/runbooks/GITHUB-DOWN.md`,
  `frontend/docs/SOCIAL_SIGN_IN.md`, with section 9.5 of `docs/DEPLOYMENT.md`)
- Branch: `claude/project-thread-s728f5`, created from `logic-exploitation`

## Decisions taken
- Old audits and proposals stay where they are and are marked Historical in `docs/README.md`. Moving them would break
  links in the changelog.
- The index lost its "Modified" and "In-links" columns: they were counted by hand and wrong for most files.
- ADRs were not rewritten. Only dead links in 0014 and 0016 changed.

## Changes per commit (message only — NO SHAs)
1. `docs: correct the deployment, backup and monitoring guides`
2. `docs: correct the release, staging, CI and workflow guides`
3. `docs: correct the mobile app guides for the three apps`
4. `docs: correct the application map, admin API examples and index`

## Verification
- Every statement changed was compared with the code, compose files and workflows on this branch.
- `make check`: see the report of the task.
- Relative links outside `docs/changelog/`, `docs/history/` and `docs/worklog/` checked with a script. Those left broken
  are in Historical files.

## Unverified
- Nothing was checked on the production VM: which containers, volumes and backup settings it has now comes from the
  compose files and scripts.

## Follow-ups / out-of-lane findings
- `infrastructure/deploy/backup/backup.sh` (`VOLUMES`) and `restore.sh` (`EXPECTED_VOLUMES`) omit
  `saas_platform_weft_chat_data`, so attachments of the production chat are not backed up unless `backup.env` on the VM
  adds it.
- `infrastructure/deploy/deploy.yml`: the loop that makes new mTLS certificates omits `reviewer-console`.
- `frontend/.github/workflows/build-apk.yml`: the per-ABI links in the top-level `apk_urls` of `app-release.json` name
  files that are no longer uploaded.
- `shared/infra/docgen/generator.go` says `audit_logs` and `chat_messages`; the collections are `audit_log` and `messages`.
- `.github/workflows/build-and-publish.yml` still builds the `chat-service` image, which production does not run.
- `AI_CONTEXT.md`, for the owner to fold: production chat already runs the weft image with staff levels (known open
  item); side-loaded APKs are now signed with one upload key (known open item).

## Open questions
- none
