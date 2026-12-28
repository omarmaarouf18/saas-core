# Worklog: MONITOR-BOT — private Telegram bot for monitoring

## Task and scope
- Task ID: MONITOR-BOT
- Item IDs covered: issue #45 (alert delivery)
- Allowed paths: `infrastructure/deploy/monitor/**`, `scripts/test_monitor_bot.sh`, `docs/runbooks/MONITORING.md`, this file
- Agent branch: claude/monitor-bot, created from logic-exploitation

## Decisions taken
- Owner: a private bot of their own, only for monitoring, instead of the ready healthchecks.io bot and two groups.
- healthchecks.io sends the first alert through the same bot, so a dead VM still alerts. The token is therefore stored there too.
- Read-only. The bot runs as a throwaway user without the Docker socket and reads one status file written by `hostcheck.sh`.
- Owner: registration needs a code that a command on the server prints. It works once, for 10 minutes, and is void after 5 wrong codes, so a stranger who finds the bot first cannot become its owner.
- Webhook bodies are fixed texts: a check's own message could hold quotes and break the JSON, which would lose the alert.
- Python standard library only: it is on the VM's Ubuntu already and parses JSON safely.

## Changes per commit (message only — NO SHAs)
1. `feat(MONITOR-BOT): private Telegram bot for alerts and server status`
2. `fix(MONITOR-BOT): survive a broken Telegram answer and a failed re-pairing`

## Verification
- `scripts/test_monitor_bot.sh` — 11 tests, OK (the real process against a fake Telegram API)
- `infrastructure/deploy/monitor/test/hostcheck-local.sh` — HOSTCHECK RESULT: PASS

## Unverified
- Nothing ran against the real Telegram API, healthchecks.io or the production VM.
- The systemd unit was only checked with `systemd-analyze verify`; its sandbox and memory cap have not run under systemd.

## Follow-ups / out-of-lane findings
- UptimeRobot's free plan cannot call the bot, its alerts stay on email.

## Open questions
- none
