#!/usr/bin/env bash
#
# scripts/test_continuity.sh — tests for scripts/continuity (CONTINUITY).
#
# The first group is the drift guard: it renders the real workflow files, so a
# change to deploy.yml or build-and-publish.yml that the GitHub-free path
# cannot follow fails here instead of during an outage.
set -uo pipefail

ROOT="$(git rev-parse --show-toplevel)"
DIR="$ROOT/scripts/continuity"
fails=0

check() { # check <name> <exit status of the condition>
	if [ "$2" -eq 0 ]; then
		printf 'ok   %s\n' "$1"
	else
		printf 'FAIL %s\n' "$1"
		fails=$((fails + 1))
	fi
}

if ! python3 -c 'import yaml' 2>/dev/null; then
	if [ -n "${CI:-}" ]; then
		echo "FAIL PyYAML is missing in CI"
		exit 1
	fi
	echo "SKIP test_continuity.sh: PyYAML is missing (sudo dnf install python3-pyyaml)"
	exit 0
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
sha="$(git -C "$ROOT" rev-parse HEAD)"

# --- rendering the real workflows -------------------------------------------
deploy="$ROOT/infrastructure/deploy/deploy.yml"
python3 "$DIR/render_steps.py" deploy "$deploy" >"$tmp/steps.sh"
check "deploy.yml renders" $?
bash -n "$tmp/steps.sh" && ! grep -q '\${{' "$tmp/steps.sh"
check "rendered deploy steps are plain bash" $?
python3 "$DIR/render_steps.py" sync "$ROOT/.github/workflows/build-and-publish.yml" "$sha" >"$tmp/sync.sh"
check "build-and-publish.yml sync step renders" $?
bash -n "$tmp/sync.sh" && grep -q "|:$sha|" "$tmp/sync.sh"
check "sync step puts the commit into the image tags" $?

sed 's/if: always()/if: cancelled()/' "$deploy" >"$tmp/bad.yml"
! python3 "$DIR/render_steps.py" deploy "$tmp/bad.yml" >/dev/null 2>&1
check "an unknown condition is refused" $?
sed 's/docker compose ps$/echo ${{ github.actor }}/' "$deploy" >"$tmp/bad.yml"
! python3 "$DIR/render_steps.py" deploy "$tmp/bad.yml" >/dev/null 2>&1
check "an unknown expression is refused" $?

# --- pinned versions ---------------------------------------------------------
go="$(sed -n 's/^GO_VERSION=//p' "$ROOT/tools/versions.env")"
grep -qx "ARG GO_VERSION=$go" "$DIR/ci-image/Dockerfile"
check "ci-image Go version matches tools/versions.env" $?
flutter="$(sed -n "s/.*flutter-version: '\(.*\)'/\1/p" "$ROOT/.github/workflows/ci.yml" | head -n 1)"
[ -n "$flutter" ] && grep -qx "ARG FLUTTER_VERSION=$flutter" "$DIR/ci-image/Dockerfile"
check "ci-image Flutter version matches ci.yml" $?

# --- deploy-remote.sh: rollback bookkeeping, with a stub docker ---------------
mkdir -p "$tmp/bin" "$tmp/home" "$tmp/payload/tree/.github/workflows"
printf '#!/bin/sh\nexit 0\n' >"$tmp/bin/docker"
# On a GitHub runner the real pgrep finds the job that runs these tests.
printf '#!/bin/sh\n[ -e %s/worker ]\n' "$tmp" >"$tmp/bin/pgrep"
chmod +x "$tmp/bin/"*
echo X=1 >"$tmp/home/.env"
mkdir "$tmp/home/certs" && touch "$tmp/home/certs/ca.key" "$tmp/payload/shipped"
echo caddy >"$tmp/payload/tree/Caddyfile"
echo workflow >"$tmp/payload/tree/.github/workflows/deploy.yml"
cp "$DIR/deploy-remote.sh" "$tmp/payload/"
remote_deploy() { # remote_deploy <compose content> <health: 0|1>
	echo "$1" >"$tmp/payload/tree/docker-compose.yml"
	cat >"$tmp/payload/steps.sh" <<-EOF
		run_step env '' ok 'echo CERTS_CHANGED=1 >> "\$GITHUB_ENV"'
		run_step health health-check ok 'echo "FAILED_SERVICES= svc" >> "\$GITHUB_OUTPUT"; [ "\$CERTS_CHANGED" = 1 ]; exit $2'
		run_step after '' ok 'echo after >> "$tmp/trace"'
		run_step rollback '' failed-health-check 'git checkout -q HEAD~1 -- docker-compose.yml; echo "rollback\${HEALTH_CHECK_FAILED_SERVICES}" >> "$tmp/trace"'
		run_step cleanup '' always 'echo cleanup >> "$tmp/trace"'
	EOF
	: >"$tmp/trace"
	HOME="$tmp/home" PATH="$tmp/bin:$PATH" bash "$tmp/payload/deploy-remote.sh" "$tmp/payload" "$tmp/ws" "$sha" >"$tmp/out" 2>&1
}
remote_deploy v1 0
check "a healthy deploy succeeds" $?
[ "$(tr '\n' ' ' <"$tmp/trace")" = "after cleanup " ]
check "a healthy deploy runs no rollback" $?
remote_deploy v2 0
! remote_deploy v3-bad 1
check "a failed health check fails the deploy" $?
[ "$(tr '\n' ' ' <"$tmp/trace")" = "rollback svc cleanup " ] && [ "$(cat "$tmp/ws/docker-compose.yml")" = v2 ]
check "it rolls back to the previous version" $?
! remote_deploy v4-bad 1
[ "$(cat "$tmp/ws/docker-compose.yml")" = v2 ]
check "a second failure in a row still rolls back to the good version" $?

touch "$tmp/worker"
! remote_deploy v5 0 && [ "$(cat "$tmp/ws/docker-compose.yml")" = v2 ]
check "it does nothing while a GitHub job runs on the VM" $?
rm "$tmp/worker"

# --- push-gitlab.sh, with local repositories as GitHub and GitLab -------------
mkdir "$tmp/hub" "$tmp/lab"
git init -q -b main "$tmp/hub/r.git"
git init -q --bare -b main "$tmp/lab/r.git"
git -C "$tmp/hub/r.git" commit -q --allow-empty -m one
git -C "$tmp/hub/r.git" branch extra
git init -q -b main "$tmp/hub/empty.git"
push() { REPOS="empty r" GIT_BASE="$tmp/hub" GITLAB_BASE="$tmp/lab" SNAPSHOT_DIR="$tmp/snap" bash "$DIR/push-gitlab.sh" >"$tmp/out" 2>&1; }
push && [ "$(git -C "$tmp/lab/r.git" rev-parse main)" = "$(git -C "$tmp/hub/r.git" rev-parse main)" ]
check "push-gitlab copies the branches" $?
git -C "$tmp/hub/r.git" checkout -q extra
git -C "$tmp/hub/r.git" commit -q --amend --allow-empty -m rebased
git -C "$tmp/hub/r.git" checkout -q main
push && [ "$(git -C "$tmp/lab/r.git" rev-parse extra)" = "$(git -C "$tmp/hub/r.git" rev-parse extra)" ]
check "a rebased work branch is followed" $?
git -C "$tmp/hub/r.git" branch -q -D extra
push && git -C "$tmp/lab/r.git" rev-parse -q --verify extra >/dev/null
check "a branch deleted on GitHub stays on GitLab" $?
old="$(git -C "$tmp/lab/r.git" rev-parse main)"
git -C "$tmp/hub/r.git" commit -q --amend --allow-empty -m rewritten
! push && [ "$(git -C "$tmp/lab/r.git" rev-parse main)" = "$old" ]
check "a rewritten main is reported and not copied" $?

if [ "$fails" -ne 0 ]; then
	echo "$fails continuity test(s) failed"
	exit 1
fi
echo "all continuity tests passed"
