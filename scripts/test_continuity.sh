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

bash "$DIR/build-payload.sh" "$ROOT" "$sha" "$tmp/built" >"$tmp/out" 2>&1
check "build-payload.sh builds the release" $?
cmp -s "$tmp/built/steps.sh" "$tmp/steps.sh" && [ -s "$tmp/built/tree/docker-compose.yml" ] &&
	[ "$(head -n 1 "$tmp/built/ancestors")" = "$sha" ]
check "the release holds the steps, the files and its history" $?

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
mkdir "$tmp/home/certs" && touch "$tmp/home/certs/ca.key" "$tmp/payload/shipped" "$tmp/payload/ancestors"
echo caddy >"$tmp/payload/tree/Caddyfile"
echo workflow >"$tmp/payload/tree/.github/workflows/deploy.yml"
cp "$DIR/deploy-remote.sh" "$tmp/payload/"
remote_deploy() { # remote_deploy <compose content> <health: 0|1>
	echo "$1" >"$tmp/payload/tree/docker-compose.yml"
	cat >"$tmp/payload/steps.sh" <<-EOF
		run_step env '' ok 'echo CERTS_CHANGED=1 >> "\$GITHUB_ENV"'
		run_step health health-check ok 'echo "FAILED_SERVICES= svc" >> "\$GITHUB_OUTPUT"; [ "\$CERTS_CHANGED" = 1 ]; exit $2'
		run_step after '' ok 'echo after >> "$tmp/trace"'
		run_step rollback '' failed-deploy 'git checkout -q HEAD~1 -- docker-compose.yml; echo "rollback\${HEALTH_CHECK_FAILED_SERVICES}" >> "$tmp/trace"'
		run_step cleanup '' always 'echo cleanup >> "$tmp/trace"'
	EOF
	: >"$tmp/trace"
	HOME="$tmp/home" PATH="$tmp/bin:$PATH" bash "$tmp/payload/deploy-remote.sh" "$tmp/payload" "$tmp/ws" "$sha" >"$tmp/out" 2>&1
}
remote_deploy v1 0
check "a healthy deploy succeeds" $?
[ "$(tr '\n' ' ' <"$tmp/trace")" = "after cleanup " ]
check "a healthy deploy runs no rollback" $?
ln "$tmp/ws/Caddyfile" "$tmp/mounted" # what the running Caddy has mounted
echo caddy2 >"$tmp/payload/tree/Caddyfile"
remote_deploy v2 0 && [ "$(cat "$tmp/mounted")" = caddy ] && [ "$(cat "$tmp/ws/Caddyfile")" = caddy2 ]
check "a new Caddyfile is a new file, so deploy.yml sees the change" $?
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
# --- updater.sh: when it deploys and when it must not -------------------------
# Commits a < b < c; x is unrelated. The stub docker serves the release in
# $tmp/release and reports $tmp/live as the running image.
a=$(printf 'a%.0s' {1..40}) b=$(printf 'b%.0s' {1..40}) c=$(printf 'c%.0s' {1..40}) x=$(printf 'd%.0s' {1..40})
mkdir "$tmp/ubin"
cat >"$tmp/ubin/docker" <<EOF
#!/bin/bash
case "\$*" in
*saas-api-gateway) echo "ghcr.io/o/saas-core-api-gateway:\$(cat "$tmp/live")" ;;
*release.sha*) cat "$tmp/release-sha" ;;
"pull -q "*/release:main) [ ! -e "$tmp/gitlab-down" ] ;;
create*) echo id ;;
cp*) cp -R "$tmp/release/." "\${@: -1}" ;;
*) echo "\$*" >>"$tmp/docker-log" ;;
esac
EOF
printf '#!/bin/sh\n[ -e %s/worker ]\n' "$tmp" >"$tmp/ubin/pgrep"
chmod +x "$tmp/ubin/"*
release() { # release <sha> <ancestors...>: what GitLab offers
	echo "$1" >"$tmp/release-sha"
	mkdir -p "$tmp/release/tree"
	echo "    image: ghcr.io/o/saas-core-api-gateway:$1" >"$tmp/release/tree/docker-compose.yml"
	printf '%s\n' "$@" >"$tmp/release/ancestors"
	# shellcheck disable=SC2016 # expanded by the stub
	printf 'echo "$3" >>%s/deployed; exit "$(cat %s/deploy-rc)"\n' "$tmp" "$tmp" >"$tmp/release/deploy-remote.sh"
}
fresh() { # fresh <live sha>: a new VM, with no history
	vm="$(mktemp -d "${tmp:?}/vm.XXXX")"
	mkdir "$vm/state"
	rm -f "${tmp:?}/worker" "${tmp:?}/gitlab-down"
	echo "$1" >"$tmp/live"
	echo 0 >"$tmp/deploy-rc"
	grace=0
}
update() { # update <expected sha deployed, or none>
	: >"$tmp/deployed"
	STATE_DIR="$vm/state" WORKSPACE="$vm/ws" GRACE_MIN="$grace" PATH="$tmp/ubin:$PATH" \
		bash "$DIR/updater.sh" >"$tmp/out" 2>&1
	urc=$?
	[ "$(cat "$tmp/deployed")" = "${1/none/}" ]
}
fresh "$a" && release "$b" "$a" && update "$b"
check "updater deploys a release GitHub did not" $?
grep -q "tag .*/api-gateway:$b ghcr.io/omarmaarouf18/saas-core-api-gateway:$b" "$tmp/docker-log"
check "updater names the GitLab image like the GitHub one" $?
fresh "$b" && release "$b" "$a" && update none
check "updater leaves an up-to-date VM alone" $?
fresh "$b" && release "$a" && update none
check "a stale GitLab copy does not roll back" $?
fresh "$x" && release "$b" "$a" && update none
check "a release that lacks the running commit is not deployed" $?
fresh "$b" && release "$b" "$a" && update none && echo "$a" >"$tmp/live" && update none
check "a rollback is not undone" $?
release "$c" "$b" "$a" && update "$c"
check "the next release after a rollback is deployed" $?
fresh "$a" && release "$b" "$a" && git init -q "$vm/ws" && cp "$tmp/release/tree/docker-compose.yml" "$vm/ws/" &&
	git -C "$vm/ws" add -A && git -C "$vm/ws" commit -q -m x && update none
check "a release that failed through GitHub is not tried again" $?
echo reverted >"$vm/ws/docker-compose.yml" && git -C "$vm/ws" commit -qam revert && update none
check "a revert right after a GitHub deploy is not undone" $?
fresh "$a" && grace=10 && update none &&
	echo "$b $(($(date +%s) - 700))" >"$vm/state/waiting" && update "$b"
check "updater gives GitHub its grace time first" $?
fresh "$a" && touch "$tmp/worker" && update none
check "updater waits for a running GitHub job" $?
fresh "$a" && touch "$vm/state/HOLD" && update none
check "HOLD stops the updater" $?
fresh "$a" && touch "$tmp/gitlab-down" && update none && [ "$urc" -eq 0 ]
check "GitLab being down is not an error" $?
fresh "$a" && echo 75 >"$tmp/deploy-rc" && update "$b" && [ "$urc" -eq 0 ] && echo 0 >"$tmp/deploy-rc" && update "$b"
check "updater tries again after another deploy was in the way" $?
fresh "$a" && echo 1 >"$tmp/deploy-rc" && update "$b" && [ "$urc" -ne 0 ] && [ -s "$vm/state/FAILED" ] && update none
check "a failed deploy leaves FAILED and is not repeated" $?

# --- deploy.yml: a delayed GitHub job must not replace a newer release --------
sed "s|/home/deploybot|$tmp/ghome|g" "$tmp/steps.sh" >"$tmp/guard-steps.sh"
cat >"$tmp/guard.sh" <<EOF
docker() { echo "ghcr.io/o/saas-core-api-gateway:\$(cat "$tmp/live")"; }
run_step() { [ "\$1" != "Refuse to Replace a Newer Release" ] || (eval "\$4"); }
source "$tmp/guard-steps.sh"
EOF
guard() { # guard <commit subject> <sha in the job's docker-compose.yml> [sha before the commit]
	job="$(mktemp -d "${tmp:?}/job.XXXX")"
	git init -q "$job"
	echo "    image: ghcr.io/o/saas-core-api-gateway:${3:-before}" >"$job/docker-compose.yml"
	git -C "$job" add -A
	git -C "$job" commit -q -m "before"
	echo "    image: ghcr.io/o/saas-core-api-gateway:$2" >"$job/docker-compose.yml"
	echo "$1" >"$job/other"
	git -C "$job" add -A
	git -C "$job" commit -q -m "$1"
	(cd "$job" && bash -e "$tmp/guard.sh") >"$tmp/out" 2>&1
}
grep -q 'Refuse to Replace a Newer Release' "$tmp/guard-steps.sh"
check "deploy.yml has the step that refuses older releases" $?
mkdir -p "$tmp/ghome/.continuity/tree"
touch "$tmp/ghome/.continuity-deploy.lock" "$tmp/ghome/.continuity/tree/Caddyfile"
echo "$b" | tee "$tmp/ghome/.continuity/sha" >"$tmp/live"
printf '%s\n' "$b" "$a" >"$tmp/ghome/.continuity/ancestors"
echo running >"$tmp/ghome/.continuity/tree/docker-compose.yml"
sync="deploy: sync full structure and update image tags to commit"
! guard "$sync $a" "$a" && grep -q 'is older than the running' "$tmp/out" && [ "$(cat "$job/docker-compose.yml")" = running ]
check "deploy.yml refuses a delayed older release" $?
! guard "docs: edit" "$a" "$a" && grep -q 'is older than the running' "$tmp/out"
check "deploy.yml refuses an unrelated commit that keeps older tags" $?
guard "$sync $c" "$c"
check "deploy.yml deploys a newer release" $?
guard "revert: rollback" "$a"
check "deploy.yml allows a deliberate rollback" $?
echo "$c" >"$tmp/live"
guard "$sync $a" "$a"
check "deploy.yml ignores the record once GitHub deployed again" $?

# --- gitlab-ci.sh: no minutes for a commit that GitHub deployed ----------------
ci="$tmp/ci" && mkdir -p "$ci/bin" "$ci/work"
cat >"$ci/bin/wget" <<'EOF'
#!/bin/bash
# GitHub hides a private repository from a caller without the token.
[[ "$*" == *"Authorization: Bearer test-token"* ]] && [ -e "$CI_ANSWER" ] && cat "$CI_ANSWER"
EOF
cat >"$ci/bin/docker" <<'EOF'
#!/bin/bash
echo "docker $*" >>"$CI_LOG"
EOF
chmod +x "$ci/bin/"*
gitlab_job() { # gitlab_job <job> <pipeline source>
	: >"$ci/log"
	(cd "$ci/work" && git init -q . 2>/dev/null
		CI_ANSWER="$ci/answer" CI_LOG="$ci/log" PATH="$ci/bin:$PATH" CI_PIPELINE_SOURCE="$2" CI_COMMIT_SHA="$sha" \
			DEPLOY_STATUS_TOKEN="${status_token-test-token}" CI_COMMIT_BRANCH=work CI_REGISTRY=r CI_REGISTRY_USER=u CI_REGISTRY_PASSWORD=p CI_REGISTRY_IMAGE=r/i \
			bash "$DIR/gitlab-ci.sh" "$1") >/dev/null 2>&1
}
mkdir -p "$ci/work/infrastructure/deploy"
echo 'image: x/saas-core-api-gateway:IMAGE_TAG' >"$ci/work/infrastructure/deploy/docker-compose.prod.yml"
echo "\"message\": \"deploy: sync full structure and update image tags to commit $sha\"" >"$ci/answer"
gitlab_job e2e push && [ ! -s "$ci/log" ] && [ ! -e "$ci/work/ci-passed" ]
check "a release that GitHub deployed is not tested again" $?
gitlab_job publish push && [ ! -s "$ci/log" ]
check "and not published" $?
status_token="" gitlab_job e2e push && [ -s "$ci/log" ]
check "without the read token it tests" $?
rm -rf "$ci/work/ci-passed"
gitlab_job e2e web && [ -s "$ci/log" ] && [ -e "$ci/work/ci-passed/e2e" ]
check "a pipeline started by hand always tests" $?
rm -rf "$ci/work/ci-passed" "$ci/answer"
gitlab_job e2e push && [ -s "$ci/log" ] && gitlab_job publish push && [ ! -s "$ci/log" ]
check "without an answer from GitHub it tests; one passed job does not publish" $?
mkdir -p "$ci/work/ci-passed" && echo "$sha" | tee "$ci/work/ci-passed/gate" >"$ci/work/ci-passed/e2e"
gitlab_job publish push && grep -q 'push -q r/i/api-gateway' "$ci/log"
check "after both jobs passed it publishes" $?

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
