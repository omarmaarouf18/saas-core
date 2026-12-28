#!/usr/bin/env bash
#
# scripts/continuity/updater.sh — takes over a release that GitHub did not
# deploy (CONTINUITY). Runs on the production VM as deploybot, every 5 minutes
# (quickdelivery-updater.timer). Installed by install-updater.sh; runbook:
# docs/runbooks/GITHUB-DOWN.md.
#
# The GitLab pipeline publishes a small "release" image after a commit on main
# passed its tests and its service images are in the GitLab registry. This
# script deploys that release when ALL of these hold:
#   - it contains the commit that is running now (never older, never diverged,
#     so a stale GitLab copy cannot roll production back)
#   - it was never running or tried here before (so a rollback, by hand or
#     after a failed health check, is not undone)
#   - it has been available for GRACE_MIN minutes, which leaves the normal
#     GitHub deploy its turn
#   - no GitHub job is running on this VM, and STATE_DIR/HOLD does not exist
#
# It does not ask whether GitHub is up: a release that is not running after the
# grace time is reason enough, whatever part of GitHub is stuck.
#
# After a failed deploy it leaves STATE_DIR/FAILED, which hostcheck.sh reports.
set -euo pipefail

GITLAB_IMAGES="${GITLAB_IMAGES:-registry.gitlab.com/omarmaarouf-group/saas-core}"
GITHUB_IMAGES="${GITHUB_IMAGES:-ghcr.io/omarmaarouf18}"
WORKSPACE="${WORKSPACE:-$HOME/actions-runner/_work/saas-core-deploy/saas-core-deploy}"
STATE_DIR="${STATE_DIR:-/var/lib/quickdelivery-updater}"
GRACE_MIN="${GRACE_MIN:-10}"

say() { echo "updater: $*"; }
seen() { grep -qxF -- "$1" "$STATE_DIR/seen" 2>/dev/null; }
mark_seen() { seen "$1" || echo "$1" >>"$STATE_DIR/seen"; }

[ ! -e "$STATE_DIR/HOLD" ] || {
	say "on hold ($STATE_DIR/HOLD exists)"
	exit 0
}

live="$(docker inspect --format '{{.Config.Image}}' saas-api-gateway 2>/dev/null || true)"
live="${live##*:}"
[[ "$live" =~ ^[0-9a-f]{40}$ ]] || {
	say "no running release found; the first deploy on a VM is started by hand"
	exit 0
}
mark_seen "$live"

release="$GITLAB_IMAGES/release:main"
docker pull -q "$release" >/dev/null || {
	say "no release from GitLab (error above); GitHub deploys are not affected"
	exit 0
}
sha="$(docker inspect --format '{{index .Config.Labels "release.sha"}}' "$release")"
[[ "$sha" =~ ^[0-9a-f]{40}$ ]] || {
	say "ERROR: $release has no usable release.sha label" >&2
	exit 1
}
short="${sha:0:8}"

if [ "$sha" = "$live" ]; then
	say "up to date ($short)"
	exit 0
fi
tried_by_github() { # the last two workspace commits: a deploy, and a revert of it
	local commit
	for commit in HEAD HEAD~1; do
		git -C "$WORKSPACE" show "$commit:docker-compose.yml" 2>/dev/null | grep -F ":$sha" >/dev/null && return 0
	done
	return 1
}
if seen "$sha" || tried_by_github; then
	say "$short ran or was tried here before; leaving ${live:0:8} running"
	exit 0
fi

payload="$(mktemp -d)"
trap 'rm -rf "$payload"' EXIT
container="$(docker create "$release" none)"
docker cp -q "$container:/." "$payload" || {
	docker rm "$container" >/dev/null
	exit 1
}
docker rm "$container" >/dev/null
if ! grep -qxF -- "$live" "$payload/ancestors"; then
	say "GitLab's $short does not contain the running ${live:0:8}; not deploying it"
	exit 0
fi

# Grace time, counted from the first run that saw this release.
now="$(date +%s)"
first="$(sed -n "s/^$sha //p" "$STATE_DIR/waiting" 2>/dev/null || true)"
if [ -z "$first" ]; then
	first="$now"
	echo "$sha $now" >"$STATE_DIR/waiting"
fi
if [ $((now - first)) -lt $((GRACE_MIN * 60)) ]; then
	say "$short is ready; waiting $GRACE_MIN minutes for the normal deploy"
	exit 0
fi
if pgrep -f 'Runner\.Worker' >/dev/null; then
	say "a GitHub job is running on this VM; waiting for it"
	exit 0
fi

say "GitHub has not deployed $short; deploying it from GitLab"
services="$(sed -n "s|.*/saas-core-\([a-z-]*\):$sha\$|\1|p" "$payload/tree/docker-compose.yml" | sort -u)"
[ -n "$services" ]
for svc in $services; do
	docker pull -q "$GITLAB_IMAGES/$svc:$sha" >/dev/null
	docker tag "$GITLAB_IMAGES/$svc:$sha" "$GITHUB_IMAGES/saas-core-$svc:$sha"
	docker rmi "$GITLAB_IMAGES/$svc:$sha" >/dev/null # drops the extra name only
done

rc=0
bash "$payload/deploy-remote.sh" "$payload" "$WORKSPACE" "$sha" </dev/null || rc=$?
if [ "$rc" -eq 75 ]; then
	say "another deploy is running; trying again later"
	exit 0
fi
mark_seen "$sha"
if [ "$rc" -ne 0 ]; then
	echo "deploy of $short from GitLab failed at $(date -u +%FT%TZ)" >"$STATE_DIR/FAILED"
	exit 1
fi
rm -f "$STATE_DIR/FAILED"
say "deployed $short from GitLab"
