#!/usr/bin/env bash
#
# scripts/continuity/push-gitlab.sh — copy every branch and tag from GitHub to
# GitLab (CONTINUITY). .github/workflows/mirror-gitlab.yml runs it on every push
# and every six hours; it also works from the laptop.
#
# usage: scripts/continuity/push-gitlab.sh
#
# The first push of a repository creates it in the group as a private project.
# It never deletes and never overwrites history on GitLab: if GitHub is emptied
# or a branch there is rewritten, the GitLab copy keeps the old commits and the
# run ends with an error that names the repository.
#
# Settings (environment): GITLAB_BASE (git@gitlab.com:omarmaarouf-group), REPOS, GIT_BASE and
# SNAPSHOT_DIR as in snapshot.sh (the local mirrors are shared with it).
set -euo pipefail

REPOS="${REPOS:-saas-core saas-core-deploy quick-delivery-mobile kyc-reviewer-console logiclink weft waddify-ios-certificates}"
GIT_BASE="${GIT_BASE:-https://github.com/omarmaarouf18}"
CACHE="${SNAPSHOT_DIR:-$HOME/quickdelivery-continuity}/cache"
GITLAB_BASE="${GITLAB_BASE:-git@gitlab.com:omarmaarouf-group}"

mkdir -p "$CACHE"
copy() { # copy <repo>
	local mirror="$CACHE/$1.git"
	if [ -d "$mirror" ]; then
		git -C "$mirror" remote update --prune >/dev/null || return 1
	else
		git clone -q --mirror "$GIT_BASE/$1.git" "$mirror" || return 1
	fi
	if [ -z "$(git -C "$mirror" for-each-ref --count=1 refs/heads refs/tags)" ]; then
		echo "empty $1"
		return 0
	fi
	git -C "$mirror" push -q "$GITLAB_BASE/$1.git" 'refs/heads/*:refs/heads/*' 'refs/tags/*:refs/tags/*' || return 1
	echo "ok $1"
}

failed=""
for repo in $REPOS; do
	copy "$repo" || failed="$failed $repo"
done
[ -z "$failed" ] || {
	echo "ERROR: not fully copied:$failed (a rejected branch was rewritten on GitHub; look before forcing it)" >&2
	exit 1
}
