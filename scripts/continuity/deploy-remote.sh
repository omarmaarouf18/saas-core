#!/usr/bin/env bash
#
# scripts/continuity/deploy-remote.sh — the production-VM half of a deploy
# without GitHub (CONTINUITY). Not run by hand: deploy-direct.sh sends it over
# SSH, and updater.sh takes it from the GitLab release. It puts the new deployment files into the
# runner's own workspace as a commit (deploy.yml's rollback restores the last
# good version, or HEAD~1 until one is recorded), checks that every image is
# present, then runs the deploy.yml steps rendered by render_steps.py.
#
# usage: deploy-remote.sh <payload dir> <workspace> <commit sha>
# exit 75: another deploy is running, nothing was done
set -euo pipefail

PAYLOAD="$1"
WORKSPACE="$2"
SHA="$3"
FILES=(docker-compose.yml Caddyfile .github/workflows/deploy.yml)

die() {
	echo "deploy-remote: $*" >&2
	exit 1
}

busy() {
	echo "deploy-remote: $*" >&2
	exit 75
}

# deploy.yml waits for this lock before it touches anything.
exec 9>"${HOME}/.continuity-deploy.lock"
flock -n 9 || busy "another deploy without GitHub is running"
if pgrep -f 'Runner\.Worker' >/dev/null; then
	busy "a GitHub Actions job is running on this VM; wait for it to finish"
fi
# This run holds the lock; its own copy of that step must not wait for it.
export CONTINUITY_DEPLOY=1

[ -f "$HOME/.env" ] || die "$HOME/.env is missing: restore it first (docs/runbooks/BACKUP-RESTORE.md)"

mkdir -p "$WORKSPACE"
cd "$WORKSPACE"
[ -d .git ] || git init -q -b main

commit() { # commit <message>: commit FILES if they differ from HEAD
	git add -A -- "${FILES[@]}"
	if ! git rev-parse -q --verify HEAD >/dev/null || ! git diff --cached --quiet; then
		git -c user.name=continuity -c user.email=continuity@localhost commit -q -m "$1"
	fi
}

# A rollback leaves the previous docker-compose.yml on disk, uncommitted.
# Commit what is really deployed first, so HEAD~1 below is that version.
if [ -f docker-compose.yml ] && git rev-parse -q --verify HEAD >/dev/null; then
	commit "continuity: record the files that were on disk before a direct deploy"
fi
OLD_HEAD="$(git rev-parse -q --verify HEAD || true)"

for f in "${FILES[@]}"; do
	mkdir -p "$(dirname "$f")"
	# A new file, not new content in the old one: the running Caddy has the old
	# one mounted, and deploy.yml would then see no change to load.
	cp --remove-destination "$PAYLOAD/tree/$f" "$f"
done
ln -sfn "$HOME/.env" .env

restore_files() {
	[ -z "$OLD_HEAD" ] || git checkout -q "$OLD_HEAD" -- "${FILES[@]}"
}

# Every image must be here before anything is touched. The deploy-direct.sh
# side has already shipped what it could.
missing=0
while read -r image; do
	if docker image inspect "$image" >/dev/null 2>&1 || docker pull -q "$image" >/dev/null 2>&1; then
		continue
	fi
	# `docker save | docker load` can lose the registry digest (depends on the
	# image store). The tag then proves nothing by itself, so accept it only
	# for images deploy-direct.sh shipped in this run.
	tag="${image%@sha256:*}"
	if [ "$tag" != "$image" ] && grep -qxF -- "$tag" "$PAYLOAD/shipped" && docker image inspect "$tag" >/dev/null 2>&1; then
		echo "WARNING: $tag has no registry digest on this VM; deploying it by tag"
		sed -i "s|${image}|${tag}|" docker-compose.yml
		continue
	fi
	echo "missing image: $image" >&2
	missing=1
done < <(docker compose config --images | sort -u)
if [ "$missing" -ne 0 ]; then
	restore_files
	die "images are missing and cannot be pulled; nothing was changed"
fi

# On a new VM deploy.yml would generate the mTLS certificates itself, but with
# key files the containers cannot read and none for the reviewer console. Give
# it a complete set to restore instead (docs/DEPLOYMENT.md, mode 644).
if [ ! -f "$HOME/certs/ca.key" ] && [ ! -f certs/ca.key ]; then
	echo "New VM: generating the mTLS certificates in $HOME/certs"
	mkdir -p "$HOME/certs"
	cp "$PAYLOAD/generate-certs.sh" "$HOME/certs/"
	bash "$HOME/certs/generate-certs.sh" >/dev/null 2>&1 || die "could not generate the certificates"
	rm "$HOME/certs/generate-certs.sh"
	chmod 600 "$HOME/certs/ca.key"
fi

commit "deploy: direct deploy of commit $SHA (continuity, without GitHub)"

# --- the parts of the Actions runner that deploy.yml relies on --------------
STATE="$(mktemp -d)"
trap 'rm -rf "$STATE"' EXIT
export GITHUB_ENV="$STATE/env"
: >"$GITHUB_ENV"
FAILED=0
FAILED_DEPLOY=0

run_step() { # run_step <name> <id> <condition> <script>
	local name="$1" id="$2" condition="$3" line rc=0
	case "$condition" in
	ok) [ "$FAILED" -eq 0 ] || return 0 ;;
	failed) [ "$FAILED" -eq 1 ] || return 0 ;;
	failed-deploy) [ "$FAILED_DEPLOY" -eq 1 ] || return 0 ;;
	always) ;;
	*) die "unknown condition $condition" ;;
	esac
	echo
	echo "##### $name"
	printf '%s' "$4" >"$STATE/step.sh"
	export GITHUB_OUTPUT="$STATE/output"
	: >"$GITHUB_OUTPUT"
	bash -e "$STATE/step.sh" 9>&- || rc=$?
	while IFS= read -r line; do
		[[ "$line" =~ ^[A-Z_][A-Z0-9_]*= ]] || die "unsupported GITHUB_ENV line in '$name'"
		export "${line?}"
	done <"$GITHUB_ENV"
	if [ "$id" = "health-check" ]; then
		HEALTH_CHECK_FAILED_SERVICES="$(sed -n 's/^FAILED_SERVICES=//p' "$GITHUB_OUTPUT")"
		export HEALTH_CHECK_FAILED_SERVICES
	fi
	if [ "$rc" -ne 0 ]; then
		echo "##### FAILED (exit $rc): $name"
		FAILED=1
		case "$id" in deploy | health-check) FAILED_DEPLOY=1 ;; esac
	fi
}

# shellcheck source=/dev/null
source "$PAYLOAD/steps.sh"

echo
if [ "$FAILED" -ne 0 ]; then
	die "DEPLOY FAILED for $SHA; read the output above (deploy.yml rolls back by itself when the containers do not start or are not healthy)"
fi
# deploy.yml reads this to refuse a delayed job that would deploy an older commit.
mkdir -p "$HOME/.continuity/tree"
rm -f "$HOME/.continuity/sha"
cp docker-compose.yml Caddyfile "$HOME/.continuity/tree/"
cp "$PAYLOAD/ancestors" "$HOME/.continuity/ancestors"
echo "$SHA" >"$HOME/.continuity/sha"
echo "DEPLOY_VERIFIED: $SHA"
