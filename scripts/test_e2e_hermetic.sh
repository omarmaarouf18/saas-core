#!/usr/bin/env bash
#
# scripts/test_e2e_hermetic.sh — regression tests for scripts/e2e-hermetic.sh
# (CI-GATES, #37). Uses throwaway Go modules; needs no Mongo or Redis.
# No `set -e`: a failing check must be reported, not abort the run.
set -uo pipefail

ROOT="$(git rev-parse --show-toplevel)"
SCRIPT="$ROOT/scripts/e2e-hermetic.sh"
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

mkmod() { # mkmod <dir> <test body>
	mkdir -p "$tmp/$1"
	printf 'module example.test/%s\n\ngo 1.26\n' "$1" >"$tmp/$1/go.mod"
	cat >"$tmp/$1/fake_test.go" <<GO
package e2e

import (
	"os/exec"
	"testing"
)

func TestHermetic_Fake(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "x", "./cmd")
	$2
}
GO
	cat >"$tmp/$1/stack_test.go" <<'GO'
package e2e

import "testing"

func TestNeedsStack(t *testing.T) { t.Fatal("needs the staging stack") }
GO
}

mkmod pass ''
mkmod skip 't.Skip("no mongo")'
mkmod fail 't.Fatal("wrong route")'
mkdir -p "$tmp/none"
cp "$tmp/pass/stack_test.go" "$tmp/none/"

out="$(E2E_HERMETIC_DIR="$tmp/pass" bash "$SCRIPT" 2>&1)"
check "runs only the hermetic test" 0 "--- PASS: TestHermetic_Fake" $? "$out"
out="$(E2E_HERMETIC_DIR="$tmp/skip" bash "$SCRIPT" 2>&1)"
check "a skipped test blocks" 1 "TestHermetic_Fake did not run" $? "$out"
out="$(E2E_HERMETIC_DIR="$tmp/fail" bash "$SCRIPT" 2>&1)"
check "a failing test blocks" 1 "BLOCKED: hermetic e2e tests failed" $? "$out"
out="$(E2E_HERMETIC_DIR="$tmp/none" bash "$SCRIPT" 2>&1)"
check "no hermetic tests blocks" 1 "no hermetic tests found" $? "$out"
out="$(bash "$SCRIPT" --list 2>&1)"
check "selects the push test of the real suite" 0 "TestPushBE_NotificationServiceDeliversViaFCMOAuth" $? "$out"

if [ "$fails" -ne 0 ]; then
	printf '%d check(s) failed\n' "$fails"
	exit 1
fi
echo "all e2e-hermetic checks passed"
