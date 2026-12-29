#!/usr/bin/env bash
#
# scripts/test_deploy_rollback.sh — runs the real steps of
# infrastructure/deploy/deploy.yml that validate the Caddyfile, deploy, check
# health and roll back (DEPLOY-ROLLBACK), with a stub docker that keeps the
# state a VM would have. render_steps.py turns the steps into bash.
set -uo pipefail

ROOT="$(git rev-parse --show-toplevel)"
fails=0

check() { # check <name> <exit status of the condition>
	if [ "$2" -eq 0 ]; then
		printf 'ok   %s\n' "$1"
	else
		printf 'FAIL %s\n' "$1"
		sed 's/^/     | /' "$tmp/out"
		fails=$((fails + 1))
	fi
}

if ! python3 -c 'import yaml' 2>/dev/null; then
	if [ -n "${CI:-}" ]; then
		echo "FAIL PyYAML is missing in CI"
		exit 1
	fi
	echo "SKIP test_deploy_rollback.sh: PyYAML is missing (sudo dnf install python3-pyyaml)"
	exit 0
fi

tmp="$(mktemp -d)" || exit 1
trap 'rm -rf "$tmp"' EXIT
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
python3 "$ROOT/scripts/continuity/render_steps.py" deploy "$ROOT/infrastructure/deploy/deploy.yml" |
	sed "s|/home/deploybot|$tmp/home|g" >"$tmp/steps.sh"

# The stub. $VM/compose is what runs now, $VM/mounted is a hard link to the
# Caddyfile Caddy was created with (a bind mount follows the inode), and
# $VM/loaded is the content Caddy read when it started. Words in the files make
# things fail: UPFAILS and UNHEALTHY in the compose file, INVALID (refused by
# `caddy validate`) and CRASHES (valid, but Caddy does not come up) in the
# Caddyfile.
mkdir -p "$tmp/bin" "$tmp/vm" "$tmp/home"
cat >"$tmp/bin/docker" <<'STUB'
#!/bin/bash
start_caddy() {
	ln -f Caddyfile "$VM/mounted"
	cp Caddyfile "$VM/loaded"
}
case "$*" in
"compose config --services") printf 'api-gateway\ncaddy\n' ;;
"compose config --format json") echo '{"name": "proj"}' ;;
"compose run --rm --no-deps -T caddy caddy validate "*) ! grep -q INVALID Caddyfile ;;
"compose up -d --force-recreate --no-deps caddy") start_caddy ;;
"compose up "*)
	echo "up" >>"$VM/log"
	cp docker-compose.yml "$VM/compose"
	[ -e "$VM/mounted" ] || start_caddy
	! grep -q UPFAILS docker-compose.yml
	;;
"ps --format {{.Names}}") echo saas-caddy ;;
"container inspect saas-caddy --format"*) echo proj ;;
"exec saas-caddy sha256sum "*) sha256sum "$VM/mounted" ;;
"exec saas-caddy wget "*localhost*) exit 1 ;; # as in the real image: see deploy.yml
"exec saas-caddy wget "*) ! grep -q CRASHES "$VM/loaded" ;;
"exec saas-"*" curl "*) if grep -q UNHEALTHY "$VM/compose"; then printf 503; else printf 200; fi ;;
exec*) exit 1 ;;
esac
STUB
printf '#!/bin/sh\n' >"$tmp/bin/sleep"
chmod +x "$tmp/bin/"*

# Runs only the steps under test, with the same conditions GitHub applies.
cat >"$tmp/run.sh" <<'RUN'
FAILED=0 FAILED_DEPLOY=0 RAN=""
run_step() {
	case "$1" in
	"Validate Caddyfile" | "Deploy Container Services" | "Verify All Service Health" | "Record the Last Good Version" | "Rollback on Failure") RAN="$RAN$1;" ;;
	*) return 0 ;;
	esac
	case "$3" in
	ok) [ "$FAILED" -eq 0 ] || return 0 ;;
	failed-deploy) [ "$FAILED_DEPLOY" -eq 1 ] || return 0 ;;
	*) echo "unexpected condition $3"; exit 99 ;;
	esac
	echo "##### $1"
	printf '%s' "$4" >"$T/step.sh"
	: >"$T/output"
	if ! GITHUB_OUTPUT="$T/output" bash -e "$T/step.sh"; then
		FAILED=1
		case "$2" in deploy | health-check) FAILED_DEPLOY=1 ;; esac
	fi
	if [ "$2" = health-check ]; then
		HEALTH_CHECK_FAILED_SERVICES="$(sed -n 's/^FAILED_SERVICES=//p' "$T/output")"
		export HEALTH_CHECK_FAILED_SERVICES
	fi
}
source "$T/steps.sh"
[ "$RAN" = "Validate Caddyfile;Deploy Container Services;Verify All Service Health;Record the Last Good Version;Rollback on Failure;" ] || { echo "steps: $RAN"; exit 98; }
exit "$FAILED"
RUN

# A release: a commit, with new files on disk like after the runner's checkout.
git init -q -b main "$tmp/ws"
release() { # release <compose content> <Caddyfile content>
	rm -f "$tmp/ws/docker-compose.yml" "$tmp/ws/Caddyfile"
	printf 'services:\n  caddy:\n  # %s\n' "$1" >"$tmp/ws/docker-compose.yml"
	echo "$2" >"$tmp/ws/Caddyfile"
	git -C "$tmp/ws" add -A
	git -C "$tmp/ws" commit -q -m "$1"
	: >"$tmp/vm/log"
	(cd "$tmp/ws" && T="$tmp" VM="$tmp/vm" PATH="$tmp/bin:$PATH" bash "$tmp/run.sh") >"$tmp/out" 2>&1
	rc=$?
	return "$rc"
}
rolled_back() { # rolled_back: the job failed, and the rollback says it worked
	[ "$rc" -eq 1 ] && grep -q "ROLLED BACK" "$tmp/out"
}
running() { # running <compose content> <Caddyfile content>: what serves now
	grep -q "# $1\$" "$tmp/vm/compose" && [ "$(cat "$tmp/vm/loaded")" = "$2" ]
}

release "v1" "caddy 1" && running "v1" "caddy 1"
check "a good release is deployed" $?
[ "$(cat "$tmp/home/.last-good/Caddyfile")" = "caddy 1" ]
check "and recorded as the last good version" $?

rm -r "${tmp:?}/home/.last-good"
release "v2 UNHEALTHY" "caddy 2"
rolled_back && running "v1" "caddy 1"
check "with nothing recorded yet it goes back to the previous commit" $?

release "v3" "caddy 3" && running "v3" "caddy 3"
check "a changed Caddyfile is loaded" $?
release "v4 UNHEALTHY" "caddy 4"
rolled_back && running "v3" "caddy 3"
check "a rollback restores the Caddyfile too" $?
release "v5 UNHEALTHY" "caddy 5"
rolled_back && running "v3" "caddy 3"
check "a second bad release in a row goes back to the good one" $?
release "v6 UPFAILS" "caddy 3"
rolled_back && running "v3" "caddy 3"
check "containers that do not start are rolled back" $?
release "v7" "caddy CRASHES"
rolled_back && running "v3" "caddy 3" && grep -q "Failed: caddy" "$tmp/out"
check "a Caddy that does not come up is rolled back" $?

release "v8" "caddy INVALID"
[ "$rc" -eq 1 ] && running "v3" "caddy 3" && [ ! -s "$tmp/vm/log" ]
check "an invalid Caddyfile stops the deploy before any container is touched" $?
[ "$(cat "$tmp/ws/Caddyfile")" = "caddy 3" ]
check "and does not stay on disk for the next restart" $?
[ "$(cat "$tmp/home/.last-good/Caddyfile")" = "caddy 3" ]
check "a failed release is never recorded as good" $?
release "v9" "caddy 9" && running "v9" "caddy 9"
check "the next good release deploys normally" $?

if [ "$fails" -ne 0 ]; then
	echo "$fails deploy rollback test(s) failed"
	exit 1
fi
echo "all deploy rollback tests passed"
