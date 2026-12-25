#!/usr/bin/env bash
#
# scripts/continuity/run-e2e.sh — the Release Gate E2E run outside GitHub
# (CONTINUITY): staging stack up, tests/e2e, staging stack down. Used by
# deploy-direct.sh and gitlab-ci.sh, from the root of the checkout to test.
#
# The staging stack needs the reviewer console image. If it is not local and
# GHCR does not answer, it is built from CONSOLE_GIT_URL (any git URL or path).
set -euo pipefail

console="ghcr.io/omarmaarouf18/kyc-reviewer-console:${KYC_CONSOLE_IMAGE_TAG:-latest}"
if ! docker image inspect "$console" >/dev/null 2>&1 && ! docker pull -q "$console" >/dev/null 2>&1; then
	[ -n "${CONSOLE_GIT_URL:-}" ] || {
		echo "ERROR: cannot pull $console; set CONSOLE_GIT_URL to a kyc-reviewer-console clone" >&2
		exit 1
	}
	src="$(mktemp -d)"
	git clone -q --depth 1 "$CONSOLE_GIT_URL" "$src"
	docker build -q -t "$console" "$src" >/dev/null
	rm -rf "$src"
fi

# staging_up.sh hands the generated credentials to the tests through this file.
GITHUB_ENV="$(mktemp)"
export GITHUB_ENV
trap 'rm -f "$GITHUB_ENV"; bash scripts/staging_down.sh' EXIT
bash scripts/staging_up.sh
while IFS= read -r line; do export "${line?}"; done <"$GITHUB_ENV"
go test -count=1 ./tests/e2e/...
