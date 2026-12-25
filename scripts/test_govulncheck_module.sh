#!/usr/bin/env bash
#
# scripts/test_govulncheck_module.sh — regression tests for
# scripts/govulncheck-module.sh (CI-GATES, #40). Uses a fake govulncheck.
# No `set -e`: a failing check must be reported, not abort the run.
set -uo pipefail

ROOT="$(git rev-parse --show-toplevel)"
fails=0

ok() { printf 'ok   %s\n' "$1"; }
fail() {
	printf 'FAIL %s: %s\n' "$1" "$2"
	fails=$((fails + 1))
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# Reports the GOWORK it sees, then valid JSON without findings.
cat >"$tmp/govulncheck" <<'SH'
#!/bin/sh
echo "${GOWORK:-unset}" >"$FAKE_LOG"
echo '{"config":{"scanner_name":"fake"}}'
SH
chmod +x "$tmp/govulncheck"

out="$(cd "$ROOT" && env -u GOWORK FAKE_LOG="$tmp/log" GOVULNCHECK_BIN="$tmp/govulncheck" \
	bash scripts/govulncheck-module.sh shared/infra 2>&1)"
rc=$?
if [ "$rc" -eq 0 ] && [ "$(cat "$tmp/log")" = "off" ]; then
	ok "the local gate scans in module mode (GOWORK=off)"
else
	fail "the local gate scans in module mode (GOWORK=off)" "exit $rc, GOWORK=$(cat "$tmp/log" 2>/dev/null): $out"
fi

# Every module of go.work must load on its own, or a GOWORK=off scan of it
# fails. -mod=readonly also catches a go.mod/go.sum that is not complete.
while read -r mod; do
	if out="$(cd "$ROOT/$mod" && GOWORK=off GOFLAGS=-mod=readonly go list -deps -test ./... 2>&1)"; then
		ok "$mod loads in module mode"
	else
		fail "$mod loads in module mode" "$(tail -n 5 <<<"$out")"
	fi
done < <(cd "$ROOT" && go work edit -json | jq -r '.Use[].DiskPath')

if [ "$fails" -ne 0 ]; then
	printf '%d check(s) failed\n' "$fails"
	exit 1
fi
echo "all govulncheck-module checks passed"
