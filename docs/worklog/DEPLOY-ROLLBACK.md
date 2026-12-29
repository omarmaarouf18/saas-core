# Worklog: DEPLOY-ROLLBACK — roll back to the last good version, Caddy included

## Task and scope
- Task ID: DEPLOY-ROLLBACK
- Item IDs covered: none (found while checking an outside DevOps review)
- Touched: `infrastructure/deploy/deploy.yml`, `scripts/continuity/`, their tests, docs. Not `docker-compose.prod.yml`.
- Branch: `claude/rollback-last-good`, from `logic-exploitation`.

## Decisions taken
- The good version is a copy of the two files in `/home/deploybot/.last-good/`, written only after every health check passed. ADR-0015 has the reasons.
- `HEAD~1` stays as the fallback until the first good deploy with this step.
- `caddy validate` runs through `docker compose run`, so it sees the real image and `.env` values. It publishes no port and replaces no container.
- A refused `Caddyfile` is also taken off the disk: Caddy mounts that path again when the VM restarts.
- The rollback also runs when `docker compose up -d` fails.
- Files are replaced with `cp --remove-destination`. A copy in place changes the file the running Caddy has mounted, and the checksum comparison then sees nothing to reload.

## Changes per commit (message only — NO SHAs)
1. `fix(DEPLOY-ROLLBACK): restore the last good version with its Caddyfile, and stop on a broken one`

## Verification
- `scripts/test_deploy_rollback.sh` runs the real steps of `deploy.yml` with a stub docker: 12 checks, PASS.
- With real Docker and the production Caddy image, service definition and `Caddyfile`: valid with and without the console password, refused with a typo while the running Caddy stayed up, admin API reachable, and the in-place copy problem reproduced.
- `make check`: PASS.

## Unverified
- The production VM and a real run of the workflow. The first deploy with this change has no recorded good version yet, so its rollback would use `HEAD~1`.

## Follow-ups / out-of-lane findings
- Fixed here because the rollback depends on it: `deploy-remote.sh` copied the `Caddyfile` in place, so a deploy without GitHub never loaded a changed one.

## Open questions
- none
