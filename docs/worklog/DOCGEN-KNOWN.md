# Worklog: DOCGEN-KNOWN — TODO cells and stale text in the maps (issue #11)

## Task and scope
- Task ID: DOCGEN-KNOWN
- Item IDs covered: issue #11
- Allowed paths (lane from the task prompt): the issue names no paths. Touched: `docs/APPLICATION_MAP.md`,
  `docs/REPOSITORY_MAP.md`, this worklog, and the hot path `shared/infra/docgen/` (generator and its test), which the
  owner granted for this issue and for the documentation line left over from #21.
- Agent branch: `agent/DOCGEN-KNOWN-stale-docs`, created from `logic-exploitation` (short SHA `2ab94ad`)

## Decisions taken
- `REPOSITORY_MAP.md`: the secret name `LOGICLINC_REPO_PAT` stays in the decommissioned-secrets row, because that was
  its real name. The diagram arrow names the GitHub App token that `build-apk.yml` uses today.

- The generator now follows a handler's method check into a same-package helper that gets `r`. Without that,
  `/users/internal/account/close` and `/erase` were listed as GET and Public; they are POST with `X-Internal-Token`.
- New test `TestNoTODOCells`: a new route without a `KnownEndpoints` entry now fails the `shared/infra` tests.

## Changes per commit (message only — NO SHAs)
1. `docs(DOCGEN-KNOWN): fix the stale unregister flow and website repo name (#11)`
2. `docs(DOCGEN-KNOWN): describe every endpoint and fail on TODO cells (#11, #21)`

## Verification
- `make check` before each commit — PASS
- `TestNoTODOCells` against the old generator — FAIL on the 15 undescribed endpoints, as intended
- Outside those 15 rows, only the `GET /auth/audit-log` row changed in the generated table

## Unverified
- none

## Follow-ups / out-of-lane findings
- `docs/DEPLOYMENT.md` and `docs/CI_CD_AND_HOOKS.md` still say `logiclinc` too. The issue does not list them.
- `POST /users/services/photo/upload` is routed with an `if`, not a `switch`, so the generator does not list it.
- The same diagram in `REPOSITORY_MAP.md` still shows `DEPLOY_REPO_PAT` and `MOBILE_REPO_PAT`, both decommissioned.

## Open questions
- none
