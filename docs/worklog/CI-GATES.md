# Worklog: CI-GATES — catch e2e fake drift early, scan in module mode (issues #37, #40)

## Task and scope
- Task ID: CI-GATES
- Item IDs covered: issues #37 and #40.
- Allowed paths (lane from the task prompt): the two issues. Hot paths they name: `.github/workflows/ci.yml`,
  `.githooks/pre-push`, `go.work.sum`, `tools/docgen/go.mod`, `tools/docgen/go.sum`, `tools/paritycheck/go.mod`.
  Also `scripts/**`, `docs/CI_CD_AND_HOOKS.md`.
- Agent branch: `claude/ci-gates`, created from `logic-exploitation`.

## Decisions taken
- #40: `GOWORK=off` in `scripts/govulncheck-module.sh` and in the CI govulncheck step only. Build, vet, tests and
  gosec stay in workspace mode.
- #40: `tools/docgen` and `tools/paritycheck` now require `shared/infra` with a `replace`, like the services do, so
  they load on their own. The gate still scans the same six modules.
- #40: the stdlib policy difference between the local gate and CI is unchanged (still an open question).
- #37: of the two options in the issue, run the tests (not a "route changed, no e2e change" check, which would also
  fire on route changes that no fake copies).
- #37: `scripts/e2e-hermetic.sh` picks every test in a `tests/e2e` file that builds a service binary, so a new one
  needs no registration. A skipped test blocks, because these tests skip when Mongo or Redis is unreachable.
- #37: CI gets a new job, `Hermetic E2E`. No existing check is renamed or removed. It is not in the ruleset of
  `main`; `make release` still waits for it, because it needs the whole `CI Gate` workflow green.

## Changes per commit (message only — NO SHAs)
1. `ci(CI-GATES): run govulncheck in module mode (#40)`
2. `ci(CI-GATES): run the hermetic e2e tests in the gate and in CI (#37)`

## Verification
- govulncheck with `GOWORK=off` on all ten `go.work` modules: no vulnerabilities. The cloud container cannot reach
  `vuln.go.dev`, so the pinned `govulncheck` read the same database from its public bucket
  (`-db https://storage.googleapis.com/go-vulndb`), here and in `make check`.
- `scripts/test_govulncheck_module.sh` (new): PASS.
- `scripts/test_e2e_hermetic.sh` (new) and `scripts/test_changed_scope.sh`: PASS.
- `scripts/e2e-hermetic.sh`: PASS. With the token-unregister route in notification-service changed on purpose (the
  drift from BE-HARDEN), it fails on `TestPushBE_NotificationServiceDeliversViaFCMOAuth`.
- `make check` (full scope) — see the pull request.

## Unverified
- none

## Follow-ups / out-of-lane findings
- `go vet ./...` in `tests/contracts` reports "using ... before checking for errors" in `user_chat_contract_test.go`
  and `user_notif_contract_test.go`. It did so before this change, and no gate runs vet there.

## Open questions
- none
