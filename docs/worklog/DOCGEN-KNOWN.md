# Worklog: DOCGEN-KNOWN — TODO cells and stale text in the maps (issue #11)

## Task and scope
- Task ID: DOCGEN-KNOWN
- Item IDs covered: issue #11
- Allowed paths (lane from the task prompt): the issue names no paths. Touched so far: `docs/APPLICATION_MAP.md`
  (prose), `docs/REPOSITORY_MAP.md`, this worklog.
- Agent branch: `agent/DOCGEN-KNOWN-stale-docs`, created from `logic-exploitation` (short SHA `2ab94ad`)

## Decisions taken
- `REPOSITORY_MAP.md`: the secret name `LOGICLINC_REPO_PAT` stays in the decommissioned-secrets row, because that was
  its real name. The diagram arrow names the GitHub App token that `build-apk.yml` uses today.

## Changes per commit (message only — NO SHAs)
1. `docs(DOCGEN-KNOWN): fix the stale unregister flow and website repo name (#11)`

## Verification
- See the final task report.

## Unverified
- none

## Follow-ups / out-of-lane findings
- `docs/DEPLOYMENT.md` and `docs/CI_CD_AND_HOOKS.md` still say `logiclinc` too. The issue does not list them.
- The same diagram in `REPOSITORY_MAP.md` still shows `DEPLOY_REPO_PAT` and `MOBILE_REPO_PAT`, both decommissioned.

## Open questions
- The TODO cells can only be filled in `shared/infra/docgen/generator.go`, a hot path that needs the owner's grant.
