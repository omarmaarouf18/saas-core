#!/usr/bin/env bash
#
# infrastructure/deploy/monitor/test/hostcheck-local.sh — local test of
# hostcheck.sh against a throwaway dockerized mini-stack and a fake
# healthchecks.io endpoint (OBS-MIN). Needs docker, curl, python3. Touches
# nothing shared: its containers are labelled with a random compose project
# that the real one does not use, and everything is removed at the end.
#
#   infrastructure/deploy/monitor/test/hostcheck-local.sh
#
# Checks:
#   1. a healthy mini-stack logs the ok line and pings the plain URL
#   2. a missing ping file: still exit 0, one "ping disabled" line, no ping
#   3. a container that restarted since the previous run (RestartCount
#      increased, the restart-loop signal) fails the check with a /fail ping
#   4. MemAvailable and disk thresholds breach via env overrides (hostcheck
#      cannot create disk pressure locally) and ping /fail with the reason
#   5. a container with a failing healthcheck ("unhealthy" while running)
#      fails the check with a /fail ping
#   6. a stopped container fails the check
#   7. a present backup FAILED marker fails the check
#   7b. so does a FAILED marker of the GitLab updater
#   8. all clear again: ok line and a plain success ping
#   9. the ping URL never appears in the logs or in ps during a run, and
#      bash -x is refused
#  10. with a warning ping file, critical and warning findings go to their
#      own URL and the other level stays green; a nearly full disk is critical
#  11. a container that recovers before the recheck does not alert
#  12. failed OTP emails: critical when none got through, a warning when some
#      did, nothing below the minimum
#  13. 5xx answers in the gateway log are counted, a path that looks like one
#      is not
#  14. a certificate close to its end, and one that cannot be read, warn
# shellcheck disable=SC2015 # "A && B || fail" is meant here: fail when either is false
set -euo pipefail
export LC_ALL=C

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
HC="$HERE/../hostcheck.sh"
PING_SERVER_PY="$HERE/fake_ping_server.py"

for t in docker curl python3 openssl; do
	command -v "$t" >/dev/null || {
		echo "missing tool: $t" >&2
		exit 1
	}
done

ID="qdhct-$$"
WORK="$(mktemp -d)"
PROJ="$ID-proj"
HC_A="$ID-a"       # healthy healthcheck
HC_R="$ID-restart" # restarts between two runs (docker restart)
HC_U="$ID-unheal"  # failing healthcheck
HC_L="$ID-logs"    # prints service log lines (not part of the project)
PING_PID=""
TLS_PID=""
PING_SECRET=""

cleanup() {
	local rc=$?
	[ -z "$PING_PID" ] || kill "$PING_PID" 2>/dev/null || true
	[ -z "$TLS_PID" ] || kill "$TLS_PID" 2>/dev/null || true
	docker rm -f "$HC_A" "$HC_R" "$HC_U" "$HC_L" >/dev/null 2>&1 || true
	rm -rf "$WORK"
	if [ "$rc" -eq 0 ]; then echo "HOSTCHECK RESULT: PASS"; else echo "HOSTCHECK RESULT: FAIL (exit $rc)"; fi
}
trap cleanup EXIT

pass() { printf 'PASS: %s\n' "$*"; }
fail() {
	printf 'FAIL: %s\n' "$*"
	exit 1
}
section() { printf '\n### %s\n' "$*"; }

# --- fake ping endpoint ----------------------------------------------------------
: >"$WORK/pinglog"
PING_PORT_FILE="$WORK/pingport"
python3 -I "$PING_SERVER_PY" "$WORK/pinglog" "$PING_PORT_FILE" >"$WORK/ping-fake.log" 2>&1 &
PING_PID=$!
for _ in $(seq 1 50); do [ -s "$PING_PORT_FILE" ] && break; sleep 0.1; done
[ -s "$PING_PORT_FILE" ] || fail "fake ping server did not start"
PPORT="$(cat "$PING_PORT_FILE")"
PING_SECRET="qdhc-$(od -An -N6 -tx1 /dev/urandom | tr -d ' \n')"
printf '%s\n' "http://127.0.0.1:$PPORT/$PING_SECRET" >"$WORK/ping"
chmod 600 "$WORK/ping"
echo "fake ping endpoint on 127.0.0.1:$PPORT (path kept in $WORK/ping, never echoed here)"

export COMPOSE_PROJECT="$PROJ" STATUS_DIR="$WORK/status" STATE_DIR="$WORK/state" BACKUP_STATE_DIR="$WORK/backupstate" \
	UPDATER_STATE_DIR="$WORK/updaterstate" \
	PING_FILE="$WORK/ping" WARN_PING_FILE="$WORK/ping-warning" DISK_MAX_PCT=101 DISK_CRIT_PCT=101 MEM_MIN_MB=80 \
	RECHECK_DELAY=0 CERT_HOSTS="" AUTH_CONTAINER="$HC_L" GATEWAY_CONTAINER="$HC_L"

run_hc() { # run_hc <label> [extra env via the caller's command prefix]
	local label="$1"
	# shellcheck disable=SC2174 # -m only needs to apply to the final dir
	mkdir -m 700 -p "$STATE_DIR" "$BACKUP_STATE_DIR"
	set +e
	bash "$HC" >"$WORK/log-$label" 2>&1
	local rc=$?
	set -e
	cat "$WORK/log-$label"
	[ "$rc" -eq 0 ] || fail "hostcheck exited $rc (never acceptable: the script always exits 0)"
	printf '%s\n' "$rc" >"$WORK/rc-$label"
}

ping_lines() { grep -cE "^PING /$PING_SECRET(:?/fail|/start)?( |\$)" "$WORK/pinglog" 2>/dev/null || true; }

# --- 1. healthy mini-stack -------------------------------------------------------
section "1. healthy mini-stack: ok line + plain success ping"
docker run -d --name "$HC_A" --label com.docker.compose.project="$PROJ" \
	--health-cmd 'exit 0' --health-interval 1s --health-retries 1 \
	busybox sleep 3600 >/dev/null
docker run -d --name "$HC_R" --label com.docker.compose.project="$PROJ" --restart on-failure:1 \
	busybox sh -c 'sleep 20; exit 1' >/dev/null
for i in $(seq 1 30); do
	[ "$(docker inspect -f '{{.State.Health.Status}}' "$HC_A")" = "healthy" ] && break
	[ "$i" -lt 30 ] || fail "container $HC_A did not get healthy"
	sleep 1
done
run_hc 1-ok
grep -q 'hostcheck: ok:' "$WORK/log-1-ok" || fail "healthy host did not log the ok line"
tail -n 1 "$WORK/pinglog" | grep -qE "^PING /$PING_SECRET ok: " || fail "success ping missing"
[ "$(ping_lines)" -eq 1 ] || fail "expected exactly 1 ping"
pass "ok line logged, one plain success ping"

# --- 2. ping disabled -----------------------------------------------------------
section "2. missing ping file: silent run, no ping, feature off"
PING_FILE="$WORK/no-such-ping" run_hc 2-noping
grep -q 'ping disabled (.*no-such-ping does not exist' "$WORK/log-2-noping" || fail "missing ping file not reported"
[ "$(ping_lines)" -eq 1 ] || fail "a ping was sent although the ping file is missing"
grep -q 'hostcheck: ok:' "$WORK/log-2-noping" || fail "healthy host without ping should still log ok"
pass "missing ping file: one 'ping disabled' line, ok line still logged, no ping sent"

# --- 3. restart between runs ------------------------------------------------------
section "3. container restarted since the previous run: RestartCount check"
# The engine, not `docker restart`, increments RestartCount: HC_R was started
# with a 20 s sleep and exit 1 under --restart on-failure:1, so its first
# crash restarts it (count 0 -> 1) while it stays alive (sleep long enough
# that every phase below happens between the first and second crash).
for i in $(seq 1 40); do
	[ "$(docker inspect -f '{{.RestartCount}}' "$HC_R")" -ge 1 ] &&
		[ "$(docker inspect -f '{{.State.Status}}' "$HC_R")" = "running" ] && break
	[ "$i" -lt 40 ] || fail "container $HC_R never restarted into a running state"
	sleep 1
done
run_hc 3-restart
grep -q "$HC_R RestartCount 0 -> 1 (restart loop?)" "$WORK/log-3-restart" || fail "restart not detected / not worded as expected"
[ "$(grep -cE "^PING /$PING_SECRET/fail" "$WORK/pinglog")" -eq 1 ] || fail "expected one /fail ping"
grep -qF "container $HC_R RestartCount 0 -> 1" "$WORK/pinglog" || fail "/fail body lacks the restart reason"
pass "RestartCount increase detected, /fail ping carries the container name and counts"

# --- 4. memory and disk thresholds (env overrides) --------------------------------
section "4. threshold breaches via env overrides"
MEM_MIN_MB=100000 run_hc 4-mem
grep -q 'MemAvailable.*MB <= 100000MB' "$WORK/log-4-mem" || fail "memory breach not detected"
tail -n 1 "$WORK/pinglog" | grep -qF "MemAvailable" || fail "/fail body lacks the memory reason"
pass "MemAvailable breach detected, /fail reason in the ping body"

DISK_MAX_PCT=0 run_hc 4-disk
grep -q 'disk / usage' "$WORK/log-4-disk" && grep -q '>= 0%' "$WORK/log-4-disk" || fail "disk breach not detected"
tail -n 1 "$WORK/pinglog" | grep -qF "disk / usage" || fail "/fail body lacks the disk reason"
pass "disk breach detected, /fail reason in the ping body"

# --- 5. unhealthy healthcheck while running --------------------------------------
section "5. running container with a failing healthcheck"
docker run -d --name "$HC_U" --label com.docker.compose.project="$PROJ" \
	--health-cmd 'exit 1' --health-interval 1s --health-retries 1 \
	busybox sleep 3600 >/dev/null
for i in $(seq 1 30); do
	[ "$(docker inspect -f '{{.State.Health.Status}}' "$HC_U")" = "unhealthy" ] &&
		[ "$(docker inspect -f '{{.State.Status}}' "$HC_U")" = "running" ] && break
	[ "$i" -lt 30 ] || fail "container $HC_U never became unhealthy while running"
	sleep 1
done
run_hc 5-unhealthy
grep -q "container $HC_U health=unhealthy" "$WORK/log-5-unhealthy" || fail "unhealthy container not detected"
tail -n 1 "$WORK/pinglog" | grep -qF "health=unhealthy" || fail "/fail body lacks the health reason"
pass "unhealthy (but running) container detected, /fail reason in the ping body"

# --- 6. stopped container ---------------------------------------------------------
section "6. stopped container"
docker stop "$HC_A" >/dev/null
run_hc 6-stopped
grep -q "container $HC_A is exited" "$WORK/log-6-stopped" || fail "stopped container not detected"
tail -n 1 "$WORK/pinglog" | grep -qF "$HC_A is exited" || fail "/fail body lacks the stopped-container reason"
pass "stopped container detected, /fail reason in the ping body"

# --- 7. backup FAILED marker ------------------------------------------------------
section "7. backup FAILED marker present"
# shellcheck disable=SC2174 # -m only needs to apply to the final dir
mkdir -m 700 -p "$WORK/backupstate"
printf '2026-01-01T00:00:00Z backup failed at step "upload" (exit 22)\n' >"$WORK/backupstate/FAILED"
run_hc 7-marker
grep -q 'backup FAILED marker present' "$WORK/log-7-marker" || fail "backup marker not detected"
tail -n 1 "$WORK/pinglog" | grep -qF "backup FAILED marker" || fail "/fail body lacks the backup reason"
rm -f "$WORK/backupstate/FAILED"
pass "backup FAILED marker detected, /fail reason in the ping body, marker removed"

# --- 8. all clear again ------------------------------------------------------------
mkdir -p "$WORK/updaterstate"
echo "deploy of 1234abcd from GitLab failed" >"$WORK/updaterstate/FAILED"
run_hc 7b-updater
grep -q 'updater FAILED marker present: deploy of 1234abcd' "$WORK/log-7b-updater" || fail "updater marker not detected"
rm -f "$WORK/updaterstate/FAILED"
pass "updater FAILED marker detected, marker removed"
section "8. back to healthy"
docker rm -f "$HC_R" "$HC_U" >/dev/null
docker start "$HC_A" >/dev/null
for i in $(seq 1 30); do
	[ "$(docker inspect -f '{{.State.Health.Status}}' "$HC_A")" = "healthy" ] && break
	[ "$i" -lt 30 ] || fail "container $HC_A did not get healthy again"
	sleep 1
done
run_hc 8-clear
grep -q 'hostcheck: ok:' "$WORK/log-8-clear" || fail "hosts did not recover to ok"
tail -n 1 "$WORK/pinglog" | grep -qE "^PING /$PING_SECRET ok: " || fail "recovery success ping missing"
pass "all clear: ok line and recovery success ping"
grep -q 'ping disabled' "$WORK/log-8-clear" && fail "ping file present but reported disabled"
# restart state must have been refreshed (a run that survived a restart of a
# still-living container must not re-alarm forever):
[ "$(wc -l <"$WORK/state/restart-counts")" -ge 1 ] || fail "restart-count state file not written"

# --- 9. secrets: ping URL in no log, no ps; xtrace refused ------------------------
section "9. no secrets in logs or ps; bash -x refused"
if grep -rF "$PING_SECRET" "$WORK"/log-* /dev/null 2>/dev/null | grep -qv '/dev/null'; then
	fail "ping URL or its path printed in a hostcheck log"
fi
: >"$WORK/ps.log"
(while true; do ps -eo args >>"$WORK/ps.log"; sleep 0.05; done) &
RIPMID=$!
bash "$HC" >/dev/null 2>&1
kill "$RIPMID" 2>/dev/null || true
wait "$RIPMID" 2>/dev/null || true
if grep -qF "$PING_SECRET" "$WORK/ps.log"; then
	fail "ping URL visible on a command line during the run"
fi
pass "no ping URL in any hostcheck log line or in ps during a run"
set +e
bash -x "$HC" >"$WORK/log-x" 2>&1
xrc=$?
set -e
tail -n 2 "$WORK/log-x" | grep -v '^\s*$' || true
[ "$xrc" -eq 2 ] && grep -q 'refusing to run with xtrace' "$WORK/log-x" || fail "bash -x not refused"
grep -qF "$PING_SECRET" "$WORK/log-x" && fail "xtrace printed the ping URL"
pass "bash -x refused (exit $xrc), no URL printed"

# --- 10. two levels ---------------------------------------------------------------
section "10. critical and warning findings go to their own URL"
WARN_SECRET="qdhw-$(od -An -N6 -tx1 /dev/urandom | tr -d ' \n')"
printf '%s\n' "http://127.0.0.1:$PPORT/$WARN_SECRET" >"$WORK/ping-warning"
chmod 600 "$WORK/ping-warning"
expect_pings() { # expect_pings <critical: ok|text> <warning: ok|text>, of the last run
	local crit warn
	crit="$(tail -n 2 "$WORK/pinglog" | grep -F "/$PING_SECRET")" || fail "no ping to the critical URL"
	warn="$(tail -n 2 "$WORK/pinglog" | grep -F "/$WARN_SECRET")" || fail "no ping to the warning URL"
	if [ "$1" = ok ]; then
		[[ "$crit" == "PING /$PING_SECRET ok: "* ]] || fail "critical URL should be green: $1"
	else
		[[ "$crit" == "PING /$PING_SECRET/fail "*"$1"* ]] || fail "critical URL lacks: $1"
	fi
	if [ "$2" = ok ]; then
		[[ "$warn" == "PING /$WARN_SECRET ok: "* ]] || fail "warning URL should be green"
	else
		[[ "$warn" == "PING /$WARN_SECRET/fail "*"$2"* ]] || fail "warning URL lacks: $2"
	fi
}
run_hc 10-clear
expect_pings ok ok
DISK_MAX_PCT=0 run_hc 10-warn
expect_pings ok "disk / usage"
DISK_MAX_PCT=0 DISK_CRIT_PCT=0 run_hc 10-disk
expect_pings "disk / usage" ok
docker stop -t 0 "$HC_A" >/dev/null
MEM_MIN_MB=100000 run_hc 10-both
expect_pings "$HC_A is exited" "MemAvailable"
# the bot's status file carries the same findings and is world-readable
grep -qxF "crit=container $HC_A is exited" "$WORK/status/status" || fail "status file lacks the critical finding"
grep -q '^warn=MemAvailable' "$WORK/status/status" || fail "status file lacks the warning"
grep -qE "^container=$HC_A exited [a-z]+$" "$WORK/status/status" || fail "status file lacks the container"
grep -qx "disk_max=101" "$WORK/status/status" || fail "status file lacks the disk limit"
[ "$(stat -c '%a' "$WORK/status/status")" = 644 ] || fail "status file is not readable for the bot"
grep -qE 'FAIL: CRITICAL: .*; WARNING: MemAvailable' "$WORK/log-10-both" || fail "log line does not show both levels"
pass "each level pings its own URL"

# --- 11. recheck ------------------------------------------------------------------
section "11. a container that recovers before the recheck"
(sleep 2 && docker start "$HC_A" >/dev/null) &
RECHECK_DELAY=8 run_hc 11-recheck
expect_pings ok ok
pass "no alert for a problem that is gone at the recheck"

# --- 12. OTP emails ---------------------------------------------------------------
section "12. OTP email failures"
fake_logs() { # fake_logs <line>...: a container that printed these lines on stderr
	docker rm -f "$HC_L" >/dev/null 2>&1 || true
	docker run -d --name "$HC_L" busybox sh -c 'for l; do echo "$l" >&2; done; sleep 3600' sh "$@" >/dev/null
	sleep 1
}
bad='2026/12/25 10:00:00 [RESEND] Error dispatching OTP email to private@example.com: 401'
good='2026/12/25 10:00:01 [RESEND] OTP email successfully dispatched to private@example.com (id=1)'
fake_logs "$bad" "$bad"
run_hc 12-few
expect_pings ok ok
fake_logs "$bad" "$bad" "$bad" "$good"
run_hc 12-some
expect_pings ok "OTP emails: 3 failed, 1 sent"
grep -qx 'recent=15 0 1 3' "$WORK/status/status" || fail "status file lacks the OTP counts"
fake_logs "$bad" "$bad" "$bad"
run_hc 12-none
expect_pings "OTP emails: 3 failed, none sent" ok
grep -rqF 'private@example.com' "$WORK/pinglog" "$WORK"/log-12-* && fail "a customer email left the service log"
pass "OTP failures: ignored, warning or critical as expected, no email address in a ping"

# --- 13. server errors --------------------------------------------------------------
section "13. gateway 5xx answers"
e5='2026/12/25 10:00:00 [TRAFFIC] GET /api/v1/jobs → 502 (1.2ms)'
e2='2026/12/25 10:00:00 [TRAFFIC] GET /x → 502 (1ms) → 200 (1.2ms)'
fake_logs "$e5" "$e5" "$e2"
HTTP_5XX_MIN=3 run_hc 13-below
expect_pings ok ok
HTTP_5XX_MIN=2 run_hc 13-5xx
expect_pings ok "gateway answered 2 requests with 5xx"
grep -qx 'recent=15 2 0 0' "$WORK/status/status" || fail "status file lacks the 5xx count"
pass "5xx answers counted by their real status"
docker rm -f "$HC_L" >/dev/null

# --- 14. certificates --------------------------------------------------------------
section "14. TLS certificate expiry"
openssl req -x509 -newkey rsa:2048 -nodes -days 5 -subj /CN=t.example \
	-keyout "$WORK/tls.key" -out "$WORK/tls.crt" 2>/dev/null
TPORT="$(python3 -I -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])')"
openssl s_server -accept "127.0.0.1:$TPORT" -cert "$WORK/tls.crt" -key "$WORK/tls.key" -quiet >/dev/null 2>&1 &
TLS_PID=$!
sleep 1
export CERT_HOSTS=t.example CERT_ADDR="127.0.0.1:$TPORT"
CERT_MIN_DAYS=3 run_hc 14-valid
expect_pings ok ok
grep -qxE 'cert=t.example [45]' "$WORK/status/status" || fail "status file lacks the days left"
CERT_MIN_DAYS=10 run_hc 14-soon
expect_pings ok "certificate of t.example expires in less than 10 days"
kill "$TLS_PID"
wait "$TLS_PID" 2>/dev/null || true
TLS_PID=""
run_hc 14-unread
expect_pings ok "certificate of t.example could not be read"
grep -qxE 'cert=t.example ?' "$WORK/status/status" || fail "status file should have no days for an unread certificate"
pass "certificate valid, close to its end, unreadable"
if grep -qF "$WARN_SECRET" "$WORK"/log-*; then fail "warning ping URL printed in a log"; fi
