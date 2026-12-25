#!/usr/bin/env bash
#
# scripts/e2e-hermetic.sh — run the self-contained tests of tests/e2e (CI-GATES, #37).
#
#   scripts/e2e-hermetic.sh          # run them
#   scripts/e2e-hermetic.sh --list   # print the test names only
#
# Most of tests/e2e needs the staging stack and runs only in the Release Gate.
# Some tests build the real service binaries from this checkout and run them
# against fakes of the other services. When an inter-service route changes and
# a fake does not, they fail; running them here shows that before the release.
#
# Used by .githooks/pre-push (services/** or full scope) and the
# "Hermetic E2E" job of .github/workflows/ci.yml.
#
# Selection: every Test function of a tests/e2e/*_test.go file that builds a
# service with exec.Command("go", "build", ...). Such a file must not hold
# tests that need the staging stack.
#
# Needs only Mongo and Redis (MONGO_URI / REDIS_URI, or STAGING_MONGO_URI /
# STAGING_REDIS_URI). The tests skip when these are unreachable; a skipped or
# missing test is a failure here, so the check cannot pass without running.
#
# E2E_HERMETIC_DIR overrides the test directory (scripts/test_e2e_hermetic.sh).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIR="${E2E_HERMETIC_DIR:-$ROOT/tests/e2e}"

files="$(grep -lE 'exec\.Command(Context)?\((ctx, )?"go", "build"' "$DIR"/*_test.go || true)"
names=""
if [ -n "$files" ]; then
	# shellcheck disable=SC2086 # word splitting is intended (file names without spaces under tests/e2e)
	names="$(cd "$DIR" && sed -nE 's/^func (Test[A-Za-z0-9_]+)\(t \*testing\.T\).*/\1/p' $(printf '%s\n' "$files" | sed 's|.*/||') | sort -u)"
fi
if [ -z "$names" ]; then
	echo "BLOCKED: no hermetic tests found in $DIR (see the selection rule in scripts/e2e-hermetic.sh)" >&2
	exit 1
fi
if [ "${1:-}" = "--list" ]; then
	printf '%s\n' "$names"
	exit 0
fi

export STAGING_MONGO_URI="${STAGING_MONGO_URI:-${MONGO_URI:-mongodb://localhost:27017}}"
export STAGING_REDIS_URI="${STAGING_REDIS_URI:-${REDIS_URI:-redis://localhost:6379}}"

out="$(mktemp)"
trap 'rm -f "$out"' EXIT

rc=0
(cd "$DIR" && go test -v -count=1 -run "^($(paste -sd'|' <<<"$names"))\$" .) 2>&1 | tee "$out" || rc=$?
if [ "$rc" -ne 0 ]; then
	echo "BLOCKED: hermetic e2e tests failed. If a service route changed, update the fakes in tests/e2e too." >&2
	exit 1
fi

bad=0
for n in $names; do
	if ! grep -q "^--- PASS: $n " "$out"; then
		echo "BLOCKED: $n did not run (skipped?). It needs Mongo and Redis: see the skip reason above." >&2
		bad=1
	fi
done
exit "$bad"
