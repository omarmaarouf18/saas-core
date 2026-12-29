#!/usr/bin/env bash
#
# scripts/test_check_md_shas.sh — scripts/check-md-shas.sh in a throwaway
# repository: wrong hashes block in every file of the project, ignored files
# are left alone.
set -uo pipefail
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
cd "$TMP" || exit 1
fails=0
g() { git -c user.name=t -c user.email=t@example.invalid -c core.hooksPath=/dev/null -c commit.gpgsign=false "$@"; }
check() { # check <name> <expected exit> [<expected text>]
	local out rc=0
	out="$(bash "$ROOT/scripts/check-md-shas.sh" 2>&1)" || rc=$?
	if [ "$rc" -eq "$2" ] && { [ -z "${3-}" ] || [[ "$out" == *"$3"* ]]; }; then
		echo "ok   $1"
	else
		echo "FAIL $1 (exit $rc): $out"
		fails=$((fails + 1))
	fi
}
FAKE="$(printf 'ab%.0s' {1..20})"

git init -q .
printf 'build/\n' >.gitignore
echo start >a.md
g add -A && g commit -qm first
GOOD="$(git rev-parse HEAD)"
g commit -q --allow-empty -m dropped
DROPPED="$(git rev-parse HEAD)"
g reset -q --hard "$GOOD"

echo "$GOOD" >a.md
check "a commit of this history passes" 0
echo "$FAKE" >a.md
check "a made-up hash in a tracked file blocks" 1 "non-existent SHA $FAKE in a.md"
echo "$DROPPED" >a.md
check "a commit outside this history blocks" 1 "in a.md is not reachable"
echo start >a.md
echo "$FAKE" >new.md
check "a made-up hash in a new file blocks" 1 "in new.md"
rm new.md
mkdir -p "docs/my notes"
echo "$FAKE" >"docs/my notes/b c.md"
check "a made-up hash in a name with spaces blocks" 1 "in docs/my notes/b c.md"
rm -r docs
mkdir -p build/lib
echo "$FAKE" >build/lib/README.md
check "an ignored file is left alone" 0
g add -f build/lib/README.md
check "a tracked file in an ignored folder still blocks" 1 "in build/lib/README.md"
g rm -qf --cached build/lib/README.md
rm a.md
check "a deleted file is not an error" 0
mv .git gone
check "no repository fails instead of passing" 128

[ "$fails" -eq 0 ] || exit 1
echo "all markdown SHA checks passed"
