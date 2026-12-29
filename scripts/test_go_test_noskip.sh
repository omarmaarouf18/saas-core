#!/usr/bin/env bash
#
# scripts/test_go_test_noskip.sh — regression tests for scripts/go-test-noskip.sh
# (COD-CASH-GUARD). Uses a throwaway Go module; needs no Mongo or Redis.
# No `set -e`: a failing check must be reported, not abort the run.
set -uo pipefail

ROOT="$(git rev-parse --show-toplevel)"
SCRIPT="$ROOT/scripts/go-test-noskip.sh"
fails=0

check() { # check <name> <want rc> <want text> <got rc> <output>
	if [ "$4" -eq "$2" ] && grep -qF -- "$3" <<<"$5"; then
		printf 'ok   %s\n' "$1"
	else
		printf 'FAIL %s: exit %s, output: %s\n' "$1" "$4" "$5"
		fails=$((fails + 1))
	fi
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
export GOWORK=off

run() { # run <test body>
	printf 'module example.test/noskip\n\ngo 1.26\n' >"$tmp/go.mod"
	printf 'package noskip\n\nimport "testing"\n\nfunc TestFake(t *testing.T) {\n\t%s\n}\n' "$1" >"$tmp/fake_test.go"
	(cd "$tmp" && bash "$SCRIPT" ./... 2>&1)
}

out="$(run 't.Log("fine")')"
check "a passing test passes" 0 "ok  	example.test/noskip" $? "$out"
out="$(run 't.Skip("no mongo")')"
check "a skipped test blocks" 1 "BLOCKED: skipped tests" $? "$out"
out="$(run 't.Skip("no mongo")')"
check "the skip reason is shown" 1 "no mongo" $? "$out"
out="$(run 't.Run("sub", func(t *testing.T) { t.Skip("no redis") })')"
check "a skipped subtest blocks" 1 "TestFake/sub" $? "$out"
out="$(run 't.Fatal("wrong amount")')"
check "a failing test blocks and is shown" 1 "wrong amount" $? "$out"

if [ "$fails" -ne 0 ]; then
	printf '%d check(s) failed\n' "$fails"
	exit 1
fi
echo "all go-test-noskip checks passed"
