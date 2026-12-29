#!/usr/bin/env bash
#
# scripts/go-test-noskip.sh — `go test` that fails when a test is skipped (COD-CASH-GUARD).
#
#   scripts/go-test-noskip.sh [<go test arguments>]   # in the module's directory
#
# Integration tests skip when Mongo or Redis is unreachable, which is handy on a
# laptop but makes a gate pass without running them. `go test` prints no skips
# without -v, so four subscription tests once skipped in every CI run because
# they read a misspelled variable. The gates have both services: a skip there is
# a wrong address or a missing service, never a reason to pass.
#
# Prints the package summary only; the full output when a test fails.
#
# Used by the "Test Service" step of .github/workflows/ci.yml and by
# scripts/go-test-module.sh (.githooks/pre-push).
set -euo pipefail

out="$(mktemp)"
trap 'rm -f "$out"' EXIT

rc=0
go test -v "$@" >"$out" 2>&1 || rc=$?
if [ "$rc" -ne 0 ]; then
	cat "$out"
	exit "$rc"
fi
grep -E '^(ok|\?) ' "$out" || true

if grep -qE '^ *--- SKIP: ' "$out"; then
	grep -E -B2 '^ *--- SKIP: ' "$out" >&2
	echo "BLOCKED: skipped tests (reasons above). They need Mongo and Redis: check MONGO_URI and REDIS_URI." >&2
	exit 1
fi
