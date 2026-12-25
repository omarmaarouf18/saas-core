#!/usr/bin/env bash
#
# scripts/continuity/push-gitlab.sh — copy every branch and tag from GitHub to
# GitLab (CONTINUITY). .github/workflows/mirror-gitlab.yml runs it on every push
# and every six hours; it also works from the laptop.
#
# usage: scripts/continuity/push-gitlab.sh
#
# The first push of a repository creates it in the group as a private project.
# It never deletes anything on GitLab, so an emptied GitHub account does not empty
# the copy. main, logic-exploitation and tags are never overwritten either: if one
# was rewritten on GitHub, GitLab keeps the old commits and the run ends with an
# error that names the repository. Other branches follow a rewrite, because
# rebasing a work branch is normal.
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
	local url="$GITLAB_BASE/$1.git" rc=0 branch
	local refs=('refs/tags/*:refs/tags/*')
	for branch in main logic-exploitation; do
		if git -C "$mirror" rev-parse -q --verify "refs/heads/$branch" >/dev/null; then
			refs+=("refs/heads/$branch:refs/heads/$branch")
		fi
	done
	git -C "$mirror" push -q "$url" "${refs[@]}" || rc=1
	git -C "$mirror" push -q "$url" '+refs/heads/*:refs/heads/*' '^refs/heads/main' '^refs/heads/logic-exploitation' || rc=1
	[ "$rc" -eq 0 ] || return 1
	echo "ok $1"
}

failed=""
for repo in $REPOS; do
	copy "$repo" || failed="$failed $repo"
done
[ -z "$failed" ] || {
	echo "ERROR: not fully copied:$failed (a rejected main, logic-exploitation or tag was rewritten on GitHub; look before forcing it)" >&2
	exit 1
}
