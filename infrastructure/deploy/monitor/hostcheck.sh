#!/usr/bin/env bash
#
# infrastructure/deploy/monitor/hostcheck.sh — 5-minute host health check
# (OBS-MIN) for the single production VM. systemd:
# quickdelivery-monitor.service, run by quickdelivery-monitor.timer every
# 5 minutes. Install: infrastructure/deploy/monitor/install.sh. Runbook:
# docs/runbooks/MONITORING.md.
#
# What it checks. Findings have two levels, each with its own
# healthchecks.io-compatible dead-man URL (ALERT-LEVELS), so the owner can
# route them to a loud and a quiet channel. Every run pings both: the bare URL
# when that level has no findings, /fail with the reasons as the body when it
# has. Without a WARN_PING_FILE the warnings go to the critical URL instead.
#   critical (PING_FILE): customers are affected now, or are about to be
#     - a container is not running or not healthy, seen twice RECHECK_DELAY
#       seconds apart so that a deploy in progress does not alert
#     - / is at least DISK_CRIT_PCT full (MongoDB stops when it fills up)
#     - OTP emails fail and none got through (nobody can sign in)
#     - the user check (10) fails, seen twice RECHECK_DELAY seconds apart
#   warning (WARN_PING_FILE): everything else below
#
#   1. disk: usage of / below DISK_MAX_PCT (85% of ~8 GB)
#   2. memory: MemAvailable above MEM_MIN_MB (80 MB; only ~380 MB is free)
#   3. every container of the COMPOSE project is running, and every one of
#      them that has a Docker healthcheck reports "healthy" (all of them
#      have one except saas-caddy and saas-kyc-reviewer-console, which are
#      still required to be running)
#   4. no container is restarting in a loop: RestartCount is compared with
#      the previous run's values, kept under STATE_DIR
#   5. the last backup did not fail: /var/lib/quickdelivery-backup/FAILED
#      absent (the backup also pings its own dead-man check at each run and
#      failure, see docs/runbooks/BACKUP-RESTORE.md; this check also catches
#      a backup that never runs at all)
#   6. OTP emails: failed sends in the last OTP_WINDOW, counted in the
#      auth-service log
#   7. server errors in the last HTTP_WINDOW, counted in the gateway log: many
#      5xx answers, a large share of 5xx answers, or slow reads
#   8. the public TLS certificates are valid for CERT_MIN_DAYS more days
#   9. the last fallback deploy from GitLab did not fail:
#      /var/lib/quickdelivery-updater/FAILED absent (scripts/continuity/updater.sh)
#  10. user check: signs in with a test account through Caddy and reads what
#      the app reads. A /health answers 200 whatever happens to the database;
#      this does not. Read-only: it leaves no orders, messages or tickets
#  11. push notifications: failed sends in the last PUSH_WINDOW, and a
#      notification-service that started without its database and stays so
#  12. the Telegram bot runs, if one is set up. Without it critical alerts are
#      not repeated; the warning arrives, because healthchecks.io sends it
#  13. console sign-in: wrong codes and tokens in the last LOGIN_WINDOW, counted
#      in the auth-service log
# Only counts leave the logs of 6, 7, 11 and 13: they hold emails, paths and
# addresses.
#
# Secrets: both ping URLs and the test account are secrets. They live in the root-only ping files
# (first line) and reach curl through a stdin config (-K -, like the SAS
# in backup.sh), never on a command line and never in a log — only the ping
# suffix is logged. A missing, empty or https-less ping file disables the
# feature with one log line; a failed ping is a WARN and never fails the
# check (best effort, capped at a few seconds by --connect-timeout /
# --max-time). The script always exits 0: it runs on a timer and an exit
# code would only add noise; the ping tells the owner how the host is.
# One short line always lands in the journal:
#   hostcheck: ok: disk 12%, mem 310MB, 9 containers, healthchecks ok, no restart loop, backup marker absent
#   hostcheck: FAIL: CRITICAL: container saas-auth-service health=unhealthy; WARNING: disk / usage 91% >= 85%
set -euo pipefail

# Refuse xtrace: it would print every command line, and arguments of the
# curl/docker calls could end up holding parts of the ping URL.
case $- in *x*)
	echo "hostcheck.sh: refusing to run with xtrace (set -x) enabled" >&2
	exit 2
	;;
esac

umask 077
export LC_ALL=C

COMPOSE_PROJECT="${COMPOSE_PROJECT:-saas-core-deploy}"
DISK_MAX_PCT="${DISK_MAX_PCT:-85}"
DISK_CRIT_PCT="${DISK_CRIT_PCT:-95}"
MEM_MIN_MB="${MEM_MIN_MB:-80}"
RECHECK_DELAY="${RECHECK_DELAY:-60}"
AUTH_CONTAINER="${AUTH_CONTAINER:-saas-auth-service}"
GATEWAY_CONTAINER="${GATEWAY_CONTAINER:-saas-api-gateway}"
OTP_WINDOW="${OTP_WINDOW:-30m}"
OTP_FAIL_MIN="${OTP_FAIL_MIN:-3}"
HTTP_WINDOW="${HTTP_WINDOW:-10m}"
HTTP_5XX_MIN="${HTTP_5XX_MIN:-20}"
# Fewer errors also count when they are this share of the requests: at a quiet
# hour a broken feature never gets to HTTP_5XX_MIN.
HTTP_5XX_FEW="${HTTP_5XX_FEW:-5}"
HTTP_5XX_PCT="${HTTP_5XX_PCT:-25}"
HTTP_SLOW_MIN="${HTTP_SLOW_MIN:-5}" # reads that took 5 s or more
NOTIF_CONTAINER="${NOTIF_CONTAINER:-saas-notification-service}"
PUSH_WINDOW="${PUSH_WINDOW:-30m}"
PUSH_FAIL_MIN="${PUSH_FAIL_MIN:-3}"
LOGIN_WINDOW="${LOGIN_WINDOW:-15m}"
LOGIN_WRONG_MIN="${LOGIN_WRONG_MIN:-5}"
# The sign-in request of the test account, as JSON (install.sh --set-probe).
PROBE_FILE="${PROBE_FILE:-/etc/quickdelivery-monitor/probe}"
# APP_CHECK_PROBE_KEY of the gateway; only needed while it refuses apps that are
# not ours (docs/runbooks/APP-CHECK.md).
PROBE_KEY_FILE="${PROBE_KEY_FILE:-/etc/quickdelivery-monitor/probe-key}"
PROBE_URL="${PROBE_URL:-https://api.logiclinkeg.tech}"
PROBE_ADDR="${PROBE_ADDR-127.0.0.1:443}" # the local Caddy, whatever DNS says
PROBE_SLOW_MS="${PROBE_SLOW_MS:-3000}"
PROBE_MAX_TIME="${PROBE_MAX_TIME:-8}"
BOT_FILE="${BOT_FILE:-/etc/quickdelivery-monitor/bot}"
# What /status shows; the alerts use the two windows above.
RECENT_MIN="${RECENT_MIN:-15}"
# The names in the Caddyfile, asked of the local Caddy. Empty: check off.
CERT_HOSTS="${CERT_HOSTS-api.logiclinkeg.tech kyc.logiclinkeg.tech}"
CERT_ADDR="${CERT_ADDR:-127.0.0.1:443}"
CERT_MIN_DAYS="${CERT_MIN_DAYS:-10}"
PING_FILE="${PING_FILE:-/etc/quickdelivery-monitor/ping}"
WARN_PING_FILE="${WARN_PING_FILE:-/etc/quickdelivery-monitor/ping-warning}"
STATE_DIR="${STATE_DIR:-/var/lib/quickdelivery-monitor}"
STATUS_DIR="${STATUS_DIR:-/var/lib/quickdelivery-monitor-status}"
BACKUP_STATE_DIR="${BACKUP_STATE_DIR:-/var/lib/quickdelivery-backup}"
UPDATER_STATE_DIR="${UPDATER_STATE_DIR:-/var/lib/quickdelivery-updater}"
CONNECT_TIMEOUT="${CONNECT_TIMEOUT:-5}"
MAX_TIME="${MAX_TIME:-10}"

CRIT=""
WARN=""
PING_URL=""

log() { printf 'hostcheck: %s\n' "$1"; }

# Reasons are built only from this script's own words, counts, and container-
# or backup-state text, never secrets.
crit_add() { CRIT="${CRIT}${CRIT:+; }$1"; }
fail_add() { WARN="${WARN}${WARN:+; }$1"; }

read_ping_url() { # read_ping_url <file>: sets PING_URL, disabled branch logs one line
	PING_URL=""
	[ -f "$1" ] || {
		log "ping disabled ($1 does not exist; docs/runbooks/MONITORING.md)"
		return 0
	}
	PING_URL="$(head -n 1 "$1" | tr -d '\r\n\t ')"
	[ -n "$PING_URL" ] || {
		log "ping disabled ($1 is empty)"
		return 0
	}
	case "$PING_URL" in */) PING_URL="${PING_URL%/}" ;; esac
	case "$PING_URL" in
	https://*) : ;;
	http://127.0.0.1:[0-9]*) : ;;
	*)
		log "ping disabled ($1 holds a URL this script will not use)"
		PING_URL=""
		;;
	esac
	return 0
}

ping_hc() { # ping_hc <suffix: ""|/fail> <body>; best effort, never fails
	[ -n "$PING_URL" ] || return 0
	# URL and body reach curl through a stdin config (-K -): nothing on a
	# command line (ps), the log only ever shows the suffix, never the URL.
	if ! printf 'url = "%s%s"\ndata-binary = "%s"\n' "$PING_URL" "$1" "$(printf '%s' "$2" | head -c 300)" |
		curl -K - --silent --max-time "$MAX_TIME" --connect-timeout "$CONNECT_TIMEOUT" \
			--request POST --output /dev/null --write-out '%{http_code}' >/dev/null 2>&1; then
		log "WARN: ping$1 failed (best effort; the check itself is unaffected)"
	fi
	return 0
}

# --- 1. disk -------------------------------------------------------------------
diskpct="$(df -P / | awk 'NR==2 { sub(/%$/, "", $5); print $5 }' 2>/dev/null || true)"
if [ -n "$diskpct" ] && [ "$diskpct" -ge 0 ] 2>/dev/null; then
	if [ "$diskpct" -ge "$DISK_CRIT_PCT" ]; then
		crit_add "disk / usage $diskpct% >= $DISK_CRIT_PCT%"
	elif [ "$diskpct" -ge "$DISK_MAX_PCT" ]; then
		fail_add "disk / usage $diskpct% >= $DISK_MAX_PCT%"
	fi
else
	fail_add "disk usage unknown (df failed)"
fi

# --- 2. memory -----------------------------------------------------------------
mem_mb="$(awk '$1 == "MemAvailable:" { print int($2 / 1024); exit }' /proc/meminfo 2>/dev/null || true)"
if [ -n "$mem_mb" ] && [ "$mem_mb" -ge 0 ] 2>/dev/null; then
	if [ "$mem_mb" -le "$MEM_MIN_MB" ]; then
		fail_add "MemAvailable ${mem_mb}MB <= ${MEM_MIN_MB}MB"
	fi
else
	fail_add "MemAvailable unknown (/proc/meminfo unreadable)"
fi

# --- 3+4. containers -----------------------------------------------------------
# One docker inspect over all containers; fields joined with '|', which no
# field value ever contains: <name>|<project>|<hc yes/no>|<health or "none">|
# <RestartCount>|<State.Status>. The health field is never empty, so the
# column count is stable even for containers without a healthcheck.
inspect_stack() { # sets inspect_rows
	mapfile -t inspect_rows < <(
		docker ps -aq 2>/dev/null | xargs -r docker inspect \
			--format '{{.Name}}|{{index .Config.Labels "com.docker.compose.project"}}|{{if .Config.Healthcheck}}hc{{else}}no{{end}}|{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}|{{.RestartCount}}|{{.State.Status}}' 2>/dev/null |
			awk -F'|' -v proj="$COMPOSE_PROJECT" '$2 == proj { sub(/^\//, "", $1); OFS=" "; print $1, $3, $4, $5, $6 }'
	) || true
}

stack_problems() { # one line per container that is not running or not healthy
	local row name is_hc health state_status
	if [ "${#inspect_rows[@]}" -eq 0 ]; then
		echo "no containers found for compose project $COMPOSE_PROJECT (docker unreachable or the stack is gone)"
		return 0
	fi
	for row in "${inspect_rows[@]}"; do
		read -r name is_hc health _ state_status <<<"$row"
		if [ "$state_status" != "running" ]; then
			echo "container $name is $state_status"
		elif [ "$is_hc" = "hc" ] && [ "$health" != "healthy" ]; then
			echo "container $name health=${health:-none}"
		fi
	done
}

inspect_stack
if [ -n "$(stack_problems)" ]; then
	sleep "$RECHECK_DELAY"
	RECHECK_DELAY=0 # one wait per run is enough, and the unit has a time limit
	inspect_stack
fi
while IFS= read -r problem; do
	[ -z "$problem" ] || crit_add "$problem"
done < <(stack_problems)

N_CONTAINERS=${#inspect_rows[@]}
if [ "$N_CONTAINERS" -gt 0 ]; then
	declare -A restart_now=()
	for row in "${inspect_rows[@]}"; do
		read -r name _ _ restarts _ <<<"$row"
		restart_now["$name"]="$restarts"
	done
	mkdir -p "$STATE_DIR"
	prev_counts_file="$STATE_DIR/restart-counts"
	if [ -f "$prev_counts_file" ]; then
		while read -r name prev; do
			[ -n "$prev" ] || continue
			[ -n "${restart_now["$name"]+x}" ] || continue
			if [ "$prev" -lt "${restart_now[$name]}" ]; then
				fail_add "container $name RestartCount $prev -> ${restart_now[$name]} (restart loop?)"
			fi
		done <"$prev_counts_file"
	fi
	for name in "${!restart_now[@]}"; do
		printf '%s %s\n' "$name" "${restart_now[$name]}"
	done | sort >"$prev_counts_file.new"
	mv "$prev_counts_file.new" "$prev_counts_file"
fi

# --- 5. backup failure marker ---------------------------------------------------
backup_marker="$BACKUP_STATE_DIR/FAILED"
if [ -f "$backup_marker" ]; then
	fail_add "backup FAILED marker present: $(head -c 120 "$backup_marker" | tr -s ' \n' ' ')"
fi

# --- 6. OTP emails ---------------------------------------------------------------
# One mistyped address also fails, so a few failures are needed, and it is
# critical only when no email got through in the same window.
count_log() { # count_log <container> <window> <regex>
	docker logs --since "$2" "$1" 2>&1 | grep -cE "$3" || true
}
otp_failed_re='^[0-9/]+ [0-9:.]+ \[RESEND\] Error dispatching OTP email'
otp_sent_re='^[0-9/]+ [0-9:.]+ \[RESEND\] OTP email successfully dispatched'
otp_failed="$(count_log "$AUTH_CONTAINER" "$OTP_WINDOW" "$otp_failed_re")"
if [ "$otp_failed" -ge "$OTP_FAIL_MIN" ]; then
	otp_sent="$(count_log "$AUTH_CONTAINER" "$OTP_WINDOW" "$otp_sent_re")"
	if [ "$otp_sent" -eq 0 ]; then
		crit_add "OTP emails: $otp_failed failed, none sent in $OTP_WINDOW"
	else
		fail_add "OTP emails: $otp_failed failed, $otp_sent sent in $OTP_WINDOW"
	fi
fi

# --- 7. server errors --------------------------------------------------------------
# Anchored at the end of the line: the path before it is client-controlled.
http_5xx_re='\[TRAFFIC\] .* → 5[0-9][0-9] \([^ ]*\)$'
http_5xx="$(count_log "$GATEWAY_CONTAINER" "$HTTP_WINDOW" "$http_5xx_re")"
# The container's own healthcheck asks /health every 10 seconds.
http_all="$(count_log "$GATEWAY_CONTAINER" "$HTTP_WINDOW" '\[TRAFFIC\] .* → [1-5][0-9][0-9] \([^ ]*\)$')"
http_health="$(count_log "$GATEWAY_CONTAINER" "$HTTP_WINDOW" '^[0-9/]+ [0-9:.]+ \[TRAFFIC\] GET /health → 200 \([^ ]*\)$')"
http_all=$((http_all - http_health))
if [ "$http_5xx" -ge "$HTTP_5XX_MIN" ]; then
	fail_add "gateway answered $http_5xx requests with 5xx in $HTTP_WINDOW"
elif [ "$http_5xx" -ge "$HTTP_5XX_FEW" ] && [ $((http_5xx * 100)) -ge $((http_all * HTTP_5XX_PCT)) ]; then
	fail_add "gateway answered $http_5xx of $http_all requests with 5xx in $HTTP_WINDOW"
fi
# Only GET: an upload takes as long as the phone's network needs. The stream
# and the chat socket stay open on purpose.
http_slow="$(docker logs --since "$HTTP_WINDOW" "$GATEWAY_CONTAINER" 2>&1 |
	grep -E '\[TRAFFIC\] GET .* → [1-5][0-9][0-9] \(([0-9h]+m[0-9.]+|([5-9]|[1-9][0-9]+)(\.[0-9]+)?)s\)$' |
	grep -cvE '\[TRAFFIC\] GET /api/v1/(notifications/stream|chat/ws) → ' || true)"
if [ "$http_slow" -ge "$HTTP_SLOW_MIN" ]; then
	fail_add "gateway took 5s or more for $http_slow reads in $HTTP_WINDOW"
fi

# --- 8. public TLS certificates ------------------------------------------------------
cert_days=() # "<host> <days left, or ?>"
for host in $CERT_HOSTS; do
	cert="$(timeout 10 openssl s_client -connect "$CERT_ADDR" -servername "$host" </dev/null 2>/dev/null |
		openssl x509 2>/dev/null || true)"
	cert_end="$(openssl x509 -noout -enddate <<<"$cert" 2>/dev/null | sed 's/^notAfter=//' || true)"
	cert_end="$(date -d "${cert_end:-invalid}" +%s 2>/dev/null || true)"
	cert_days+=("$host ${cert_end:+$(((cert_end - $(date +%s)) / 86400))}")
	if [ -z "$cert" ]; then
		fail_add "certificate of $host could not be read"
	elif ! openssl x509 -noout -checkend "$((CERT_MIN_DAYS * 86400))" <<<"$cert" >/dev/null 2>&1; then
		fail_add "certificate of $host expires in less than $CERT_MIN_DAYS days"
	fi
done

# --- 9. fallback deploy failure marker --------------------------------------------
if [ -f "$UPDATER_STATE_DIR/FAILED" ]; then
	fail_add "updater FAILED marker present: $(head -c 120 "$UPDATER_STATE_DIR/FAILED" | tr -s ' \n' ' ')"
fi

# --- 10. user check -----------------------------------------------------------------
probe_rows=() # "<ok|slow|fail> <ms> <HTTP status> <name>"
probe_token=""
probe_body="" # of the last request

probe_get() { # probe_get <name> <wanted status> <path> [curl config lines]
	local out code seconds ms state=ok key=""
	[ ! -s "$PROBE_KEY_FILE" ] || key="$(head -n 1 "$PROBE_KEY_FILE" | tr -cd 'A-Za-z0-9')"
	# The token reaches curl through stdin, like the ping URLs.
	# Send X-App-Version so probes pass the version gate when enforcement is on.
	out="$(printf 'url = "%s%s"\nheader = "X-App-Version: 999.0.0"\n%s\n%s\n' "$PROBE_URL" "$3" \
		"${key:+header = \"X-App-Check-Probe: $key\"}" "${4:-}" |
		curl -K - --silent --http1.1 --max-time "$PROBE_MAX_TIME" --connect-timeout "$CONNECT_TIMEOUT" \
			${PROBE_ADDR:+--connect-to "::$PROBE_ADDR"} --write-out '\n%{http_code} %{time_starttransfer}' 2>/dev/null | tr -d '\0' || true)"
	probe_body="${out%$'\n'*}"
	read -r code seconds <<<"${out##*$'\n'}" || true
	ms="$(awk -v s="${seconds:-0}" 'BEGIN { print int(s * 1000) }')"
	if [ "${code:-000}" != "$2" ]; then
		state=fail
	elif [ "$ms" -ge "$PROBE_SLOW_MS" ]; then
		state=slow
	fi
	probe_rows+=("$state $ms ${code:-000} $1")
}

run_probe() {
	local auth
	probe_rows=()
	probe_get "sign-in" 200 /api/v1/auth/login \
		"$(printf 'header = "Content-Type: application/json"\ndata-binary = "@%s"' "$PROBE_FILE")"
	probe_token="$(sed -n 's/.*"token":"\([A-Za-z0-9._-]*\)".*/\1/p' <<<"$probe_body")"
	probe_get "services list" 200 '/api/v1/users/services?limit=1'
	if [ -z "$probe_token" ]; then
		# Signed in without a token: 2-step verification is on for the account.
		[[ "${probe_rows[0]}" == fail* ]] || probe_rows[0]="fail 0 no-token sign-in"
		return 0
	fi
	auth="header = \"Authorization: Bearer $probe_token\""
	probe_get "orders" 200 /api/v1/users/jobs/mine "$auth"
	probe_get "tickets" 200 /api/v1/chat/tickets/mine "$auth"
	probe_get "notifications" 200 '/api/v1/notifications/history?limit=1' "$auth"
	# Opened the way the app opens it. A socket stays open, so curl leaves
	# after two seconds.
	probe_get "live chat" 101 "/api/v1/chat/ws?token=$probe_token" "header = \"Connection: Upgrade\"
header = \"Upgrade: websocket\"
header = \"Sec-WebSocket-Version: 13\"
header = \"Sec-WebSocket-Key: $(openssl rand -base64 16)\"
max-time = 2"
}

if [ -s "$PROBE_FILE" ]; then
	run_probe
	if grep -qv '^ok ' <<<"$(printf '%s\n' "${probe_rows[@]}")"; then
		sleep "$RECHECK_DELAY"
		run_probe
	fi
	for row in "${probe_rows[@]}"; do
		read -r state ms code name <<<"$row"
		case "$state" in
		fail) crit_add "user check: $name failed (HTTP $code)" ;;
		slow) fail_add "user check: $name took ${ms}ms" ;;
		esac
	done
else
	log "user check disabled ($PROBE_FILE does not exist; docs/runbooks/MONITORING.md)"
fi

# --- 11. push notifications ------------------------------------------------------------
push_failed_re='^[0-9/]+ [0-9:.]+ \[FCM-PUSH\] Push to user [^ ]+ failed'
push_sent_re='^[0-9/]+ [0-9:.]+ \[FCM-PUSH\] Push delivered successfully'
push_failed="$(count_log "$NOTIF_CONTAINER" "$PUSH_WINDOW" "$push_failed_re")"
if [ "$push_failed" -ge "$PUSH_FAIL_MIN" ]; then
	fail_add "push notifications: $push_failed failed, $(count_log "$NOTIF_CONTAINER" "$PUSH_WINDOW" "$push_sent_re") sent in $PUSH_WINDOW"
fi
# It serves an empty list with 200 until it is restarted, so 10 cannot see it.
notif_start="$(docker inspect --format '{{.State.StartedAt}}' "$NOTIF_CONTAINER" 2>/dev/null || true)"
if [ -n "$notif_start" ] && [ "$(count_log "$NOTIF_CONTAINER" "$notif_start" 'running without notification persistence$')" -gt 0 ]; then
	fail_add "notifications are not saved: $NOTIF_CONTAINER started without its database"
fi

# --- 12. Telegram bot -------------------------------------------------------------------
if [ -f "$BOT_FILE" ] && ! systemctl is-active --quiet quickdelivery-monitor-bot.service; then
	fail_add "the Telegram bot is not running"
fi

# --- 13. console sign-in ------------------------------------------------------------------
# recordWrongLogin in auth-service writes these lines.
login_wrong_re='^[0-9/]+ [0-9:.]+ \[CONSOLE-LOGIN\] wrong (code|token) from '
login_wrong="$(count_log "$AUTH_CONTAINER" "$LOGIN_WINDOW" "$login_wrong_re")"
if [ "$login_wrong" -ge "$LOGIN_WRONG_MIN" ]; then
	fail_add "console sign-in: $login_wrong wrong codes or tokens in $LOGIN_WINDOW"
fi

# --- result: ping, then log the outcome (the log is neutral: ok or findings) ------
summary="disk ${diskpct:-?}%, mem ${mem_mb:-?}MB, $N_CONTAINERS containers of $COMPOSE_PROJECT"
if [ -z "$CRIT$WARN" ]; then
	log "ok: $summary, healthchecks ok, no restart loop, backup marker absent"
else
	log "FAIL: ${CRIT:+CRITICAL: $CRIT}${CRIT:+${WARN:+; }}${WARN:+WARNING: $WARN}"
fi

# The Telegram bot (bot.py) reads this file as an unprivileged user, and it is
# all the bot knows. Written before the pings, so an alert's button finds it.
write_status() {
	mkdir -p "$STATUS_DIR"
	{
		printf 'time=%s\ndisk=%s\nmem=%s\ncrit=%s\nwarn=%s\n' "$(date +%s)" "${diskpct:-?}" "${mem_mb:-?}" "$CRIT" "$WARN"
		printf 'disk_max=%s\nmem_min=%s\n' "$DISK_MAX_PCT" "$MEM_MIN_MB"
		printf 'recent=%s %s %s %s %s %s\n' "$RECENT_MIN" \
			"$(count_log "$GATEWAY_CONTAINER" "${RECENT_MIN}m" "$http_5xx_re")" \
			"$(count_log "$AUTH_CONTAINER" "${RECENT_MIN}m" "$otp_sent_re")" \
			"$(count_log "$AUTH_CONTAINER" "${RECENT_MIN}m" "$otp_failed_re")" \
			"$(count_log "$NOTIF_CONTAINER" "${RECENT_MIN}m" "$push_sent_re")" \
			"$(count_log "$NOTIF_CONTAINER" "${RECENT_MIN}m" "$push_failed_re")"
		[ "${#probe_rows[@]}" -eq 0 ] || printf 'probe=%s\n' "${probe_rows[@]}"
		[ "${#cert_days[@]}" -eq 0 ] || printf 'cert=%s\n' "${cert_days[@]}"
		printf 'backup=%s\n' "$(head -n 1 "$BACKUP_STATE_DIR/last-success" 2>/dev/null || true)"
		for row in "${inspect_rows[@]}"; do
			read -r name _ health _ state_status <<<"$row"
			printf 'container=%s %s %s\n' "$name" "$state_status" "$health"
		done
	} >"$STATUS_DIR/status.new"
	chmod 755 "$STATUS_DIR"
	chmod 644 "$STATUS_DIR/status.new"
	mv "$STATUS_DIR/status.new" "$STATUS_DIR/status"
}
write_status || log "WARN: status file for the bot not written"

ping_level() { # ping_level <reasons>, to the PING_URL just read
	if [ -z "$1" ]; then
		ping_hc "" "ok: $summary"
	else
		ping_hc /fail "host not healthy: $1"
	fi
}
if [ -f "$WARN_PING_FILE" ]; then
	read_ping_url "$PING_FILE"
	ping_level "$CRIT"
	read_ping_url "$WARN_PING_FILE"
	ping_level "$WARN"
else
	read_ping_url "$PING_FILE"
	ping_level "$CRIT${CRIT:+${WARN:+; }}$WARN"
fi
exit 0
