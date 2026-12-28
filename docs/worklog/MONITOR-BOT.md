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
- Owner: the bot writes English, with one emoji at the start of a message for its severity, and `/status` shows a detailed table.
- Python standard library only: it is on the VM's Ubuntu already and parses JSON safely.

## Changes per commit (message only — NO SHAs)
1. `feat(MONITOR-BOT): private Telegram bot for alerts and server status`
2. `fix(MONITOR-BOT): survive a broken Telegram answer and a failed re-pairing`
3. `docs(MONITOR-BOT): one setup guide for monitoring, and an executable install.sh`
4. `feat(MONITOR-BOT): detailed English status`

## Verification
- `scripts/test_monitor_bot.sh` — 13 tests, OK (the real process against a fake Telegram API)
- `infrastructure/deploy/monitor/test/hostcheck-local.sh` — HOSTCHECK RESULT: PASS

## Findings during the owner's install
- `install.sh` was committed without the executable bit, so `sudo ./install.sh` said "command not found". Fixed.
- A webhook URL without `bot` before the token answers 404. Added to the runbook.
- Owner: no UptimeRobot monitor for the console, it is behind a password.

## Unverified
- The owner installed it on the production VM. As reported from there: pairing worked, the bot runs under its systemd unit, the first host check was ok and a healthchecks.io webhook test was delivered. Not run by the agent.
- Still open when this was written: the owner's confirmation that both messages of the critical test arrived, and the first ping of `qd-backup`.

## Follow-ups / out-of-lane findings
- UptimeRobot's free plan cannot call the bot, its alerts stay on email.

## Open questions
- none
