# Runbook: monitoring — uptime, backup dead-man, host health (OBS-MIN)

Owner-only procedures for the three monitoring layers of the production VM.
The scripts and units live in
[infrastructure/deploy/backup/](../../infrastructure/deploy/backup/) and
[infrastructure/deploy/monitor/](../../infrastructure/deploy/monitor/). The
backup's own dead-man section is in
[BACKUP-RESTORE.md](BACKUP-RESTORE.md#dead-man-ping-obs-min).

Setting it up on a new server or with new accounts:
[Set up from zero](#set-up-from-zero). An alert arrived:
[What to do when each alert fires](#what-to-do-when-each-alert-fires).

## The three layers

| Layer | Watches | Where it lives | Catches |
| :--- | :--- | :--- | :--- |
| 1. External uptime | public endpoints from outside the VM | UptimeRobot (free tier), poll every 5 min | VM/network down, TLS broken, Caddy dead — the whole site unreachable even while the inside "looks fine" |
| 2. Backup dead-man | the daily backup run | healthchecks.io check, pinged by `backup.sh` on /start, success and /fail | backup that never runs, hangs or dies: VM fine but backups silently broken |
| 3. Host health | the VM from the inside every 5 min | two healthchecks.io checks (critical and warning), pinged by `hostcheck.sh` on success /fail | see *Critical and warning alerts* |

Layer 1 sees what a customer sees. Layers 2 and 3 see what dashboards of
layer 1 cannot: a backup job that dies overnight, or a crash-looping
container behind a Caddy that still answers.

## Critical and warning alerts

`hostcheck.sh` sorts what it finds into two levels and pings one check for
each, so that a full night's sleep is only interrupted by the first kind:

| Check | Goes red when |
| :--- | :--- |
| `qd-critical` | a container is stopped or unhealthy (seen twice, 60 s apart, so a deploy does not alert), / is 95 % full, OTP emails fail and none got through in 30 min, a part of the [user check](#the-user-check) fails twice, 60 s apart, or the VM stopped pinging |
| `qd-warning` | / is 85 % full, memory is low, a container restarted, the backup failed, some OTP emails fail, the gateway answered 20 or more requests with 5xx in 10 min, or 5 or more that are a quarter of all requests, 5 or more reads took over 5 s in 10 min, a part of the user check takes over 3 s, 3 or more push notifications fail in 30 min, notification-service runs without its database, the Telegram bot stopped, 5 or more wrong codes or tokens at the console sign-in in 15 min, a public TLS certificate ends in less than 10 days |

Without a warning ping URL the warnings go to `qd-critical` too, so an
install from before this split keeps working.

### The user check

A container can be "healthy" and still not work: `/health` of the services
answers 200 whether or not their database does. So every 5 minutes
`hostcheck.sh` does what the app does, through Caddy, with an account of its own:

| Part | Request | Fails when, for example |
| :--- | :--- | :--- |
| Sign-in | `POST /api/v1/auth/login` | Mongo, Redis or auth-service does not work |
| Services list | `GET /api/v1/users/services` | user-service or its database |
| Orders | `GET /api/v1/users/jobs/mine` | user-service or its database |
| Tickets | `GET /api/v1/chat/tickets/mine` | chat-service or its database |
| Notifications | `GET /api/v1/notifications/history` | notification-service |
| Live chat | opens the WebSocket, sends nothing | chat-service, or Caddy or the gateway in front of it |

It creates no order, message or ticket. The account is an ordinary customer
with a random password that only the VM knows. Do not use it for anything
else, do not turn on 2-step verification for it and do not delete it: each of
these raises a critical alert.

Not covered: placing an order, sending a message, receiving a push on a phone,
and uploads. They would leave data in production.

## Set up from zero

Do the steps in this order. Everything is free. `<you>@<vm>` is the SSH login.

> [!IMPORTANT]
> Ping URLs, the bot token and the pairing code are secrets. They go into the
> password manager and into the prompts below, never into the repository, a
> chat or a ticket. The same goes for the output of any command that prints a
> URL with the token in it. [Where each secret lives](#where-each-secret-lives) lists
> them all.

### 1. The Telegram bot

The owner's bot is called زاجل. It is used for monitoring only.

1. Turn on *Settings → Privacy and Security → Two-Step Verification* in
   Telegram. Whoever takes over the account takes over the bot.
2. Send `/newbot` to [@BotFather](https://t.me/BotFather). The name can be
   Arabic. The username must be in English letters and end in `bot`.
3. Keep the token it answers with in the password manager.
4. Send `/setjoingroups` to @BotFather, choose the bot, then **Disable**. The
   bot is for one private chat. To check, open the bot's profile: it offers
   no *Add to Group*.

### 2. healthchecks.io

Create an account and three checks:

| Check | Period | Grace | Pinged by |
| :--- | :--- | :--- | :--- |
| `qd-critical` | 5 minutes | 10 minutes | `hostcheck.sh`, every 5 minutes |
| `qd-warning` | 5 minutes | 10 minutes | `hostcheck.sh`, every 5 minutes |
| `qd-backup` | 1 day | 2 hours | `backup.sh`, daily at 03:30 Africa/Cairo |

The grace of the first two covers a VM reboot. Note each check's ping URL in
the password manager: `https://hc-ping.com/<uuid>`, without a suffix or a
trailing slash. The scripts add `/start` and `/fail` themselves.

The webhooks to Telegram come in step 5, because step 4 prints their text.

### 3. UptimeRobot

Create an account and one HTTPS monitor, every 5 minutes, with email alerts:

| Monitor | URL | Expected |
| :--- | :--- | :--- |
| `qd-api-health` | `https://api.logiclinkeg.tech/health` | HTTP 200 |

There is no monitor for the console (`kyc.logiclinkeg.tech`), by owner
decision. Asked by hand, its healthy answer is HTTP 200 with the sign-in page.
The free plan cannot send to Telegram.

### 4. Install on the VM

On the laptop, take a clean clone, so that nothing depends on the state of a
working folder, and copy the two directories over:

```bash
git clone --depth 1 --branch logic-exploitation https://github.com/omarmaarouf18/saas-core ~/qd-monitor-src
git -C ~/qd-monitor-src archive HEAD infrastructure/deploy/backup infrastructure/deploy/monitor | ssh <you>@<vm> 'mkdir -p qd-monitor && tar -x -C qd-monitor'
ssh <you>@<vm>
```

Everything from here runs on the VM: the prompt must start with `<you>@<vm>`.
**Paste one command at a time and wait for it to finish.** Most of them ask
for a secret, and a second pasted line would be read as the answer.

```bash
cd ~/qd-monitor/infrastructure/deploy/monitor
```

```bash
sudo ./install.sh --set-ping
```

Paste the `qd-critical` ping URL. Input is not shown.

```bash
sudo ./install.sh --set-ping-warning
```

Paste the `qd-warning` ping URL.

```bash
sudo ./install.sh --set-bot
```

Paste the bot token. The command shows a 6-digit code: send it to the bot in
Telegram, from the account that should get the alerts. The code works once,
for 10 minutes, and is void after 5 wrong codes. Pressing Start alone
registers nobody. The command then prints the two webhooks for step 5.

```bash
sudo ./install.sh --set-probe
```

This creates the account of the user check. Press Enter for the suggested
address. The API emails a code to it: open the newest one in the
[Resend dashboard](https://resend.com/emails) and type the 6 digits.

```bash
sudo ./install.sh
```

This sets how long [logs](#logs) are kept, for the whole VM, installs the 5-minute check, runs it once and starts the bot.

The backup reports to its own check, from its own directory:

```bash
sudo ../backup/install.sh --set-ping
```

Paste the `qd-backup` ping URL. If the backup is not installed yet, follow
[BACKUP-RESTORE.md](BACKUP-RESTORE.md) first. The next daily run pings it.

### 5. Connect healthchecks.io to the bot

In healthchecks.io, *Integrations → Webhook*, add two webhooks with the texts
that `--set-bot` printed. For both, and for *down* as well as *up*: method
**POST**, the printed URL with the real token in place of `<TOKEN>`, and the
request header `Content-Type: application/json`. Leave `$NAME` as it is,
healthchecks.io fills it in.

Then switch on exactly one webhook on each check's page:

| Check | Webhook | In Telegram |
| :--- | :--- | :--- |
| `qd-critical` | *Critical* | with sound, repeated until acknowledged |
| `qd-warning` | *Normal* | silent |
| `qd-backup` | *Normal* | silent |

To see the texts again: `sudo ./install.sh --set-bot` pairs again and prints
them.

### 6. Check that it works

1. `journalctl -n 5 -o cat _SYSTEMD_UNIT=quickdelivery-monitor.service` shows
   a line that starts with `hostcheck: ok:`, and no `ping disabled` line.
   `mem` in it is the memory still available. It warns at 80 MB or less.
2. `systemctl list-timers "quickdelivery-*"` lists the monitor and the backup.
3. The pages of `qd-critical` and `qd-warning` show pings. `qd-backup` shows
   one after the next daily backup.
4. `/status` to the bot answers with services, disk, memory and last backup.
5. `/status` from another Telegram account gets no answer at all.
6. A critical alert arrives: test 1 in
   [Test each alert on purpose](#test-each-alert-on-purpose).

## How the bot behaves

It answers one Telegram account, ignores everyone else, and has no command
that changes anything on the server.

- **First alert**: healthchecks.io sends it through the bot. It arrives even
  when the VM is dead.
- **Repeats**: `bot.py` on the VM repeats a critical alert on every host check
  (5 min) until the owner presses *Acknowledge*. A dead VM cannot repeat, so then
  there is only the first alert. If only the bot stopped, a warning says so.
- **`/status`**: the result of the last host check, at most 5 minutes old:
  every service, disk and memory next to their alert limits, the 5xx errors and
  OTP emails and push notifications of the 15 minutes before that check, every
  part of the user check with its time, the last good backup, and the
  days left on each certificate. Times are Cairo time. The alerts count over
  their own windows (`HTTP_WINDOW`, `OTP_WINDOW` in `hostcheck.sh`).

## Where each secret lives

Values are never written here. Every file is root-only, mode 600. The
password manager holds a copy of each, except the test account's.

| Secret | Where | If it leaks |
| :--- | :--- | :--- |
| Bot token | VM `/etc/quickdelivery-monitor/bot`, and the URLs of both webhooks | Someone can write to the owner as the bot and read what is sent to it, but cannot reach the server. `/revoke` at @BotFather, `sudo ./install.sh --set-bot` with the new token, `sudo ./install.sh`, then replace it in both webhooks (down and up) |
| `qd-critical` ping URL | VM `/etc/quickdelivery-monitor/ping` | Someone can fake a healthy or failing server. Create a new check with the same settings and webhook, `sudo ./install.sh --set-ping`, delete the old check |
| `qd-warning` ping URL | VM `/etc/quickdelivery-monitor/ping-warning` | The same, with `--set-ping-warning` |
| `qd-backup` ping URL | VM `/etc/quickdelivery-backup/ping` | The same, with `sudo ../backup/install.sh --set-ping` |
| Sign-in of the test account | VM `/etc/quickdelivery-monitor/probe`, nowhere else | Someone can use the app as an empty customer account. Run `sudo ./install.sh --set-probe` again with a new address, then delete the old account in the app |
| App Check key of the user check | VM `/etc/quickdelivery-monitor/probe-key` and `APP_CHECK_PROBE_KEY` in the production `.env` | A modified app could read and sign in, not book. Put a new one in both places ([APP-CHECK.md](APP-CHECK.md)) |
| Pairing code | Only on the screen, for 10 minutes | Stop the command with Ctrl+C and run it again |

A plain `install.sh` never touches these files, so it is safe to re-run after
every update of the scripts. To switch pings off, delete the ping file: one
`ping disabled` line appears in the journal and nothing fails.

### Move the bot to another Telegram account

The bot knows one account at a time. Run `sudo ./install.sh --set-bot`, paste
the same token, and send the code from the new account. Then run
`sudo ./install.sh`, and replace the `chat_id` in all four webhook texts with
the ones just printed. The old account stops getting answers at once, but
keeps getting first alerts until the webhooks are changed.

## Logs

The Go services, the console and Caddy log to the systemd journal of the VM.
It keeps **14 days, at most 1 GB**, whichever comes first
([journald.conf](../../infrastructure/deploy/monitor/journald.conf)). A deploy
replaces the containers and does not touch these logs. The limits hold for the
whole journal, so also for the system's own entries.

`docker logs <name>` still works, but only shows the current container. For
anything older, on the VM:

```bash
sudo journalctl -o cat CONTAINER_NAME=saas-auth-service --since "2 days ago" --until "1 day ago"
```

- All services together: `sudo journalctl -o short-iso _TRANSPORT=journal --since "1 hour ago" | grep saas-`
- One order or user across the services: add `| grep <id>`
- Space used: `journalctl --disk-usage`

Mongo and Redis keep their own files, 30 MB each. A normal deploy does
not replace their containers.

Logs hold customer emails. Do not paste them anywhere, and do not make them
last longer without a reason. They live on the VM only: if the VM is lost, so
are they.

## Setup problems

| What you see | Why, and what to do |
| :--- | :--- |
| `sudo: ./install.sh: command not found` | The copied file is not executable. Run it as `sudo bash ./install.sh …`, with the same options |
| `fatal: not a git repository` on the laptop | The working folder is not a clone. Use the clean clone in step 4 |
| A command is refused, or a secret "does not look like" one | Several lines were pasted at once, and one was read as the answer. Paste one command at a time |
| `No such file or directory`, or `systemctl` knows no `quickdelivery-*` unit | The command ran on the laptop. The prompt must start with `<you>@<vm>` |
| The code is refused or nothing happens | It expired, or five wrong codes voided it. Run `--set-bot` again |
| The bot does not answer the owner | `systemctl status quickdelivery-monitor-bot.service` and `journalctl -u quickdelivery-monitor-bot.service`. `HTTP 401`: the token was revoked. `HTTP 409`: something else reads the same bot. After `--set-bot`, the bot runs again only once `sudo ./install.sh` has run |
| A webhook test in healthchecks.io fails with 404 | The URL is wrong. The word `bot` comes right before the token, without a space or a slash: `…telegram.org/bot<TOKEN>/sendMessage` |
| `/status` works but alerts do not arrive | The webhook: check the token in its URL, the header, and that it is switched on for that check. healthchecks.io has a *Test* button per integration |

## Test each alert on purpose

Do each of these once after the install, then whenever you feel a layer got
rusty.

1. **A critical alert, without stopping anything.** Lower one threshold, so
   that the check calls the current disk usage critical:

   ```bash
   echo DISK_CRIT_PCT=1 | sudo tee -a /etc/quickdelivery-monitor/hostcheck.env
   ```

   ```bash
   sudo systemctl start quickdelivery-monitor.service
   ```

   Expected: `qd-critical` turns red and the alert arrives in Telegram with
   sound. The bot repeats it on every following check, until *Acknowledge* is
   pressed. Then undo it:

   ```bash
   sudo sed -i '/^DISK_CRIT_PCT=1$/d' /etc/quickdelivery-monitor/hostcheck.env
   ```

   ```bash
   sudo systemctl start quickdelivery-monitor.service
   ```

   Expected: the check turns green and the bot says the problem is solved.

2. **Backup /fail (the exact alert path).** Break the SAS the way a real
   expiry would — on the VM, in the root-only config dir only:

   ```bash
   sudo cp /etc/quickdelivery-backup/sas /etc/quickdelivery-backup/sas.good
   sudo sed -i 's/.\{8\}$/0deadbeef/' /etc/quickdelivery-backup/sas   # breaks on purpose
   sudo systemctl start quickdelivery-backup.service                 # this run fails on the upload
   ```

   Expected: the upload fails with `HTTP 403 <Code>AuthenticationFailed</Code>`
   in `journalctl -u quickdelivery-backup.service`, backup.sh pings
   `<backup-url>/fail`, the healthchecks.io check page turns **red
   immediately** (a /fail does not wait for grace) and the alert
   (Telegram, silent) arrives. Then restore:

   ```bash
   sudo mv /etc/quickdelivery-backup/sas.good /etc/quickdelivery-backup/sas
   sudo systemctl start quickdelivery-backup.service
   ```

   The run succeeds, pings the plain URL and the check turns green. In this
   whole test the broken SAS never travels beyond the VM.

3. **Hostcheck fails (a real container problem, not staged).** Stop one
   service container for one grace window:

   ```bash
   docker stop saas-user-service
   ```

   Expected: the next hostcheck (within 5 min, plus the 60 s recheck) pings `<critical-url>/fail`
   with body `host not healthy: container saas-user-service is exited`, the
   check page shows the body on the *ping details* view and the alert
   arrives. Then:

   ```bash
   docker start saas-user-service
   ```

   The next hostcheck pings the success URL and everything returns to green.

   A threshold stage without touching real disk/memory: add a one-line
   override in `/etc/quickdelivery-monitor/hostcheck.env` (root, mode 600,
   e.g. `DISK_MAX_PCT=71`), `sudo systemctl start
   quickdelivery-monitor.service`, confirm the alert on `qd-warning`, then delete the line
   and run the check again.

4. **Backup dead-man (the silence detector).** In healthchecks.io UI,
   temporarily set the `qd-backup` check's Period to **1 min** with grace
   **1 min**: after ~2 min it turns red and emits the same alert pipeline
   without touching the VM. Restore Period 1 day / grace 2 h afterwards.

5. **External monitors.** The realistic test is the same one layer 2 uses —
   briefly stop the edge: `docker stop saas-caddy`, wait for a ping cycle (≤
   5 min), confirm that the UptimeRobot monitor alerts, then `docker start
   saas-caddy`. Do this at a low-traffic hour; until Caddy returns, every
   public request sees TLS/refused errors. Alternatively confirm delivery
   from the monitor dashboards' test/confirm buttons.

## What to do when each alert fires

### External uptime monitor is down (`qd-api-health`)

1. `ssh <you>@<vm>`; `docker ps --format '{{.Names}} {{.Status}}'`.
2. Caddy is the public edge: `docker logs --tail 50 saas-caddy`. If Caddy is
   dead/restarting, `docker restart saas-caddy` and watch TLS renewal logs —
   if the monitor still fails, follow the renewal troubleshooting in
   the deployment docs.
3. `systemctl status docker` for a Docker daemon problem.
4. If a service container is unhealthy follow the hostcheck section below.
5. Once all is green, note the downtime in your log; a >10 min outage that
   involved data should be followed by a successful backup run and, if data
   may have been lost, the restore procedure of BACKUP-RESTORE.md.

### `qd-backup` check is red

The daily backup did not ping success (or sent no ping at all after grace).
Work from the top of [BACKUP-RESTORE.md](BACKUP-RESTORE.md) → *When a backup
fails*; short version:

1. `systemctl status quickdelivery-backup.service` and `journalctl -u
   quickdelivery-backup.service --since -2d` — find the first ERROR line.
2. Match it against the failure table in BACKUP-RESTORE.md (SAS expired
   → renew; Disk full → free space; mongodump OOM → raise DUMP_MEMORY; …).
3. A `ping: dead-man ping disabled` line here means the ping file was
   deleted: re-add it with `install.sh --set-ping`.
4. After the fix, `sudo systemctl start quickdelivery-backup.service` must
   end with `BACKUP OK: run…` and ping the plain URL.
5. If the VM was rebooted and backups were missed for more than a day and
   the last local run is older than it should be, run the restore procedure
   (step 7) on the newest local/off-host run as soon as possible to be sure
   the last good backup is REALLY good.

### `qd-critical` or `qd-warning` check is red

Read the failure reason on the check's *ping details* page (the `/fail` body
is one line, `host not healthy: <reasons joined with "; ">`), then:

| Reason (in the body) | First reactions |
| :--- | :--- |
| `disk / usage N% >= 85%` | `docker system df`; `docker system prune -f` (orphan layers/images), `docker system prune` (Attention: deletes stopped containers too), `journalctl --vacuum-size=200M`. `/var/backups/quickdelivery` is already pruned by the backup's KEEP_LOCAL=3; if it still grew, look for a volume-fill loop |
| `MemAvailable NMB <= 80MB` | `docker stats --no-stream`, `free -h`. The usual suspects: the dump/tar sidecars during a backup (capped at 192 MB / 64 MB) and mongod. Consider reviewing the backup time or a bigger VM |
| `container <name> health=unhealthy` | `docker inspect <name> --format '{{json .State.Health.Log}}'` (the last entries show what failed), `docker logs --tail 100 <name>`. Often a dependency (Mongo/Redis) just restarted — wait one run; otherwise restart the container: `docker restart <name>` |
| `container <name> is exited` | `docker logs --tail 100 <name>`; if the logs look stale rather than crashing, `docker start <name>`; if the compose service is broken: `docker compose -p saas-core-deploy up -d <service>` from the deploy dir |
| `container <name> RestartCount a -> b (restart loop?)` | `docker events --since -10m --filter container=<name>`, `docker logs` between those times; a crash loop usually needs an app-level fix (env/config/dependency). If the loop has been building for minutes, restart once and watch |
| `no containers found for compose project saas-core-deploy` | Docker daemon gone or the whole stack being removed: `systemctl status docker`, then `docker compose up -d` from `/home/deploybot/actions-runner/_work/saas-core-deploy/saas-core-deploy` |
| `OTP emails: N failed, …` | Users cannot get sign-in codes. `docker logs --since 1h saas-auth-service 2>&1 \| grep RESEND` shows the reason: an invalid key, the Resend quota, or an unverified sender domain. Check the Resend dashboard. These lines hold customer emails: do not paste them anywhere |
| `user check: <part> failed (HTTP N)` | Users see the same. One part: the log of the service behind it ([The user check](#the-user-check)). All parts, or `HTTP 429` or `502` on sign-in: Mongo or Redis, `docker ps` and `docker logs --tail 50 saas-mongo`, `saas-redis`. `HTTP 000`: no answer in time. Then restart what hangs: `docker restart <name>`. Only sign-in fails, with 401, 403 or `no-token`: the test account was changed or deleted, run `sudo ./install.sh --set-probe` with a new address |
| `user check: <part> took Nms` | `docker stats --no-stream`, `free -h`: usually memory or a backup running. If it stays, look for slow queries in the log of saas-mongo |
| `gateway took 5s or more for N reads …` | `docker logs --since 15m saas-api-gateway 2>&1 \| grep -E '\(([0-9hm]+m[0-9.]+\|([5-9]\|[0-9]{2,})(\.[0-9]+)?)s\)'` shows the routes; then as above |
| `push notifications: N failed, …` | `docker logs --since 1h saas-notification-service 2>&1 \| grep FCM-PUSH` shows the reason: usually the Firebase key |
| `notifications are not saved: …` | notification-service started while Mongo was down and does not reconnect. `docker restart saas-notification-service` once Mongo is up |
| `console sign-in: N wrong codes or tokens …` | `docker logs --since 1h saas-auth-service 2>&1 \| grep CONSOLE-LOGIN`. `wrong code from "ip:…"` is a browser that never signed in, `"known:…"` one of the staff's own. Ask the staff first: a wrong clock on a phone does this too. `wrong token from "<id>"` means that someone had a right code of that person: if it was not them, stop them on the team page and give them a new token |
| `the Telegram bot is not running` | `systemctl status quickdelivery-monitor-bot.service` and `journalctl -u quickdelivery-monitor-bot.service -n 30`, then `sudo systemctl restart quickdelivery-monitor-bot.service`. Until then critical alerts come once and `/status` does not answer |
| `gateway answered N requests with 5xx …`, `gateway answered N of M requests …` | `docker logs --since 15m saas-api-gateway 2>&1 \| grep -E '→ 5[0-9][0-9]'` shows the routes; then the log of the service behind them |
| `certificate of <host> expires in less than 10 days` / `could not be read` | Caddy renews by itself well before that, so renewal is failing: `docker logs --since 24h saas-caddy 2>&1 \| grep -i -E 'renew\|obtain\|error'`. Usual causes: DNS no longer points to the VM, or port 80/443 is closed |
| `backup FAILED marker present: …` | The last backup run failed: see *When a backup fails* in BACKUP-RESTORE.md; the marker disappears on the next success |
| `updater FAILED marker present: …` | A release that GitHub did not deploy also failed from GitLab: see *Automatic takeover* in [GITHUB-DOWN.md](GITHUB-DOWN.md) |

The threshold names and defaults (`DISK_MAX_PCT`, `MEM_MIN_MB`, `OTP_FAIL_MIN`, `HTTP_5XX_MIN`, `PROBE_SLOW_MS`, …) are
documented at the top of
[hostcheck.sh](../../infrastructure/deploy/monitor/hostcheck.sh); tune them
in `/etc/quickdelivery-monitor/hostcheck.env` only after confirming with
`df -h /; free -m` that the VM has real headroom above the new values.

## Cost

All three layers are on free tiers: healthchecks.io free = 20 checks (3
used), UptimeRobot free = 50 monitors (1 used), and the Telegram bot costs
nothing. Keep it that way for now; if you ever outgrow them, self-hosting
healthchecks.io on the tiny VM costs more RAM than it is worth — the free
tier is fine at this scale.
