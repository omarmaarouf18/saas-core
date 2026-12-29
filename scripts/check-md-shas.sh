#!/usr/bin/env bash
#
# scripts/check-md-shas.sh — every full commit hash in the repository's
# markdown must be a commit in the history of HEAD (CLAUDE.md, "Commit SHA
# citation rules").
#
# Checks tracked *.md files and new ones that are not ignored. Ignored files,
# such as third-party documents in a build folder, are never published and are
# left alone. Run by .githooks/pre-push and .github/workflows/ci.yml.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
cd "$root"
list="$(mktemp)"
trap 'rm -f "$list"' EXIT
# A file, not a pipe: a failing git must fail the check.
git ls-files -z --cached --others --exclude-standard -- '*.md' >"$list"

failed=0
while IFS= read -r -d '' file; do
	[ -f "$file" ] || continue # deleted, not committed yet
	for sha in $(grep -aoE '[0-9a-f]{40}' -- "$file" || true); do
		if ! git cat-file -e "$sha^{commit}" 2>/dev/null; then
			echo "BLOCKED: fabricated/non-existent SHA $sha in $file"
			failed=1
		elif ! git merge-base --is-ancestor "$sha" HEAD 2>/dev/null; then
			echo "BLOCKED: SHA $sha in $file is not reachable from current branch history"
			failed=1
		fi
	done
done <"$list"
exit "$failed"
