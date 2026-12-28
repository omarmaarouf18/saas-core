#!/usr/bin/env bash
#
# scripts/continuity/build-payload.sh — everything the VM needs to deploy one
# commit without GitHub, except the images (CONTINUITY). Used by
# deploy-direct.sh and by the publish job of .gitlab-ci.yml.
#
# usage: build-payload.sh <saas-core checkout> <full commit sha> <new directory>
#
#   tree/               the deployment files, made by the normal pipeline's own step
#   steps.sh            the steps of deploy.yml, rendered by render_steps.py
#   deploy-remote.sh    runs them
#   generate-certs.sh   for a VM without certificates
#   ancestors           every commit this one contains, itself included
#   shipped             images sent without a registry (deploy-direct.sh adds them)
set -euo pipefail

SRC="$(cd "$1" && pwd)"
SHA="$2"
mkdir -p "$3/tree"
OUT="$(cd "$3" && pwd)"
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir "$work/saas-core-deploy"
ln -s "$SRC" "$work/saas-core"
python3 "$HERE/render_steps.py" sync "$SRC/.github/workflows/build-and-publish.yml" "$SHA" >"$work/sync.sh"
(cd "$work" && bash -e sync.sh) >"$work/sync.log" 2>&1 || {
	cat "$work/sync.log" >&2
	echo "build-payload: could not build the deployment files" >&2
	exit 1
}
cp -R "$work/saas-core-deploy/." "$OUT/tree/"
python3 "$HERE/render_steps.py" deploy "$SRC/infrastructure/deploy/deploy.yml" >"$OUT/steps.sh"
cp "$HERE/deploy-remote.sh" "$SRC/infrastructure/certs/generate-certs.sh" "$OUT/"
git -C "$SRC" rev-list "$SHA" >"$OUT/ancestors"
: >"$OUT/shipped"
