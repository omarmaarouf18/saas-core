# Worklog: MONITOR-PROBE — find a service that is healthy but does not work, keep the logs

## Task and scope
- Task ID: MONITOR-PROBE
- Item IDs covered: none (owner request)
- Allowed paths: `infrastructure/deploy/monitor/**`, the `logging` settings in `infrastructure/deploy/docker-compose.prod.yml`, `docs/runbooks/MONITORING.md`, one line each in `docs/DEPLOYMENT.md` and `docs/runbooks/OPS-HARDEN-cutover.md`, this file
- Agent branch: claude/monitor-probe, created from logic-exploitation

## Decisions taken
- `/health` stays as it is. Making it depend on Mongo would let a slow database restart containers or roll a release back.
- The monitor signs in as an ordinary customer and only reads. Writing an order would leave data in production.
- `install.sh --set-probe` creates the account on the VM. Its password is random and never leaves the VM.
- Logs go to the systemd journal, which is already running on the VM: no new container, no memory for one. A log service (Loki, a hosted one) stays an option.
- Mongo and Redis keep json-file: changing it would recreate them, and a deploy does not replace them.
- 14 days and 1 GB: enough to look back at a problem found late; the logs hold customer emails.
- The container logs are kept out of `/var/log/syslog`, where Ubuntu copies the journal.

## Changes per commit (message only — NO SHAs)
1. `feat(MONITOR-PROBE): check the app as a user would, keep container logs across deploys`
2. `feat(MONITOR-PROBE): warn when the Telegram bot does not run`

## Verification
- `infrastructure/deploy/monitor/test/hostcheck-local.sh` — HOSTCHECK RESULT: PASS (sections 14-16 and 18 are new)
- `scripts/test_monitor_bot.sh` — 14 tests, OK
- The staging stack, run locally: Mongo, Redis, auth-service, chat-service stopped one at a time while `/health` stayed 200 or the containers stayed "healthy"; the check went critical each time. `--set-probe` created an account there, after refusing a wrong code.
- A local journald and rsyslog: the log of a deleted container is still readable, and only with the rule it stays out of the syslog file.

## Unverified
- Nothing ran on the production VM. The journald and rsyslog part of `install.sh` ran as single commands, not through the script: there is no systemd here.
- The thresholds (3 s for a part of the check, 5 slow reads, a quarter of all requests) are guesses, tune them in `hostcheck.env`.

## Follow-ups / out-of-lane findings
- The first release with this change recreates Caddy and all Go services once: a short interruption, and their json-file logs up to then are deleted with the old containers.
- Run `install.sh` on the VM before that release. In the other order nothing breaks, but the journal has its default limits and the syslog copy until then.
- notification-service does not reconnect when it started without Mongo. The monitor now warns; the fix belongs in the service.
- `LOG_LEVEL` is set for the services and read by none of them.

## Open questions
- none
