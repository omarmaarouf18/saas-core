#!/usr/bin/env bash
#
# tool/shorebird_mode.sh: should this build go through Shorebird
# (SHOREBIRD-1, docs/SHOREBIRD.md)? Run from the Flutter project root.
#
#   no shorebird.yaml          -> enabled=false (plain flutter build, a warning)
#   shorebird.yaml, all right  -> enabled=true
#   shorebird.yaml, not right  -> exit 1, never a silent plain build: installs
#                                 of a plain build can never get a patch
#
# Reads SHOREBIRD_TOKEN (only whether it is set) and FLUTTER_VERSION (the
# version CI tests with). Writes enabled=... to $GITHUB_OUTPUT.
set -euo pipefail

YAML=shorebird.yaml
fail() {
	echo "::error::$1 (docs/SHOREBIRD.md)"
	exit 1
}

if [ ! -f "$YAML" ]; then
	echo "::warning::no shorebird.yaml: this build cannot get patches (docs/SHOREBIRD.md)"
	echo "enabled=false" >>"${GITHUB_OUTPUT:-/dev/null}"
	exit 0
fi

[ -n "${SHOREBIRD_TOKEN:-}" ] || fail "shorebird.yaml exists but the SHOREBIRD_TOKEN secret is not set"
grep -qE '^[[:space:]]+- shorebird\.yaml[[:space:]]*$' pubspec.yaml || fail "shorebird.yaml is not in the pubspec.yaml assets"

IDS=""
for CLIENT in customer console employees; do
	ID="$(sed -nE "s/^[[:space:]]+$CLIENT:[[:space:]]*([0-9a-f-]{36})[[:space:]]*\$/\1/p" "$YAML")"
	[ -n "$ID" ] || fail "shorebird.yaml has no app ID for the flavor $CLIENT"
	IDS="$IDS$ID"$'\n'
done
[ "$(printf '%s' "$IDS" | sort -u | wc -l)" -eq 3 ] || fail "two flavors share one app ID in shorebird.yaml"

# 'shorebird init' drops this line when it rewrites the file.
PIN="$(sed -nE 's/^flutter_version:[[:space:]]*([^[:space:]]+)[[:space:]]*$/\1/p' "$YAML")"
[ "$PIN" = "${FLUTTER_VERSION:?FLUTTER_VERSION is not set}" ] ||
	fail "flutter_version in shorebird.yaml is '${PIN:-missing}', CI uses $FLUTTER_VERSION"

echo "Shorebird: on (Flutter $PIN)"
echo "enabled=true" >>"${GITHUB_OUTPUT:-/dev/null}"
