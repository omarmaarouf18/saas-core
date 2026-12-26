# Worklog: ALERT-LEVELS — critical and warning alerts

## Task and scope
- Task ID: ALERT-LEVELS
- Item IDs covered: issue #45 (server side; the accounts are the owner's)
- Allowed paths: `infrastructure/deploy/monitor/**`, `docs/runbooks/MONITORING.md`, this file
- Agent branch: claude/alert-levels, created from logic-exploitation

## Decisions taken
- Owner: alerts go to Telegram only. The ready bot of healthchecks.io is used, so there is no bot token to keep.
- One ping URL per level. Without the warning URL everything goes to the first one, as before.
- A container problem counts only if it is still there 60 s later, so a deploy does not raise a critical alert.
- OTP and 5xx problems are counted in the container logs, so no service changed. Only counts are sent, never log lines.
- `fail_add` stays the name for a warning: PR #90 adds a call to it.

## Changes per commit (message only — NO SHAs)
1. `feat(ALERT-LEVELS): separate critical and warning alerts, watch OTP email, 5xx and certificates`

## Verification
- `infrastructure/deploy/monitor/test/hostcheck-local.sh` — HOSTCHECK RESULT: PASS (sections 10-14 are new)
- `shellcheck -x` on the changed scripts — no finding in new lines; a newer version than the repo's reports SC2337 on older test lines

## Unverified
- Nothing ran on the production VM, against healthchecks.io or against the real Caddy.
- The thresholds (3 OTP failures in 30 min, 20 5xx in 10 min) are guesses, tune them in `hostcheck.env`.

## Follow-ups / out-of-lane findings
- Cloudflare is not needed for monitoring; decide #17 first if it is added.

## Open questions
- none
