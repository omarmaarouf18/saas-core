# Worklog: CADDY-CHECK — the deploy asks Caddy on the address it listens on

## Task and scope
- Task ID: CADDY-CHECK
- Item IDs covered: none (found by the failed release of 2026-12-29)
- Allowed paths: `infrastructure/deploy/deploy.yml`, `scripts/test_deploy_rollback.sh`, this file
- Agent branch: `agent/CADDY-CHECK-ipv4-admin-address`

## What happened
The first deploy with the Caddy health check (DEPLOY-ROLLBACK) failed although all five services were healthy and Caddy was serving. The check asked `http://localhost:2019/`. In the Caddy image `localhost` is also `::1`, wget tries that first and gives up, and Caddy listens on `127.0.0.1` only. The rollback used the same check, so it reported a failed rollback too, while the previous version was up.

## Decisions taken
- The check asks `127.0.0.1`, in the deploy and in the rollback.
- The stub docker of `scripts/test_deploy_rollback.sh` now refuses `localhost`, as the real image does. It accepted any address before, which is why the test did not find this.

## Changes per commit (message only — NO SHAs)
- fix(deploy): check Caddy on the address it listens on

## Verification
- Real `caddy:2.11.4-alpine` with the production Caddyfile: the old command is refused, the new one passes, and it fails when Caddy is not running.
- `scripts/test_deploy_rollback.sh` fails on the old `deploy.yml` and passes on the new one. Full `make check`.

## Unverified
- A real deploy on the production VM: that is the next release.

## Follow-ups / out-of-lane findings
- none

## Open questions
- none
