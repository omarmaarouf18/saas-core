#!/usr/bin/env bash
#
# tool/ios_firebase_config.sh: write the per-app iOS Firebase config plists
# from CI secrets (APP-CHECK, docs/PUSH.md). Run from the Flutter project root.
#
#   empty or unset secret -> ::warning::, delete stale plist, continue
#   valid base64 + plist  -> write ios/Firebase/<bundle id>/GoogleService-Info.plist
#   bad base64 or plist   -> ::error::, delete written file, exit 1
#
# Reads GOOGLE_SERVICE_INFO_CUSTOMER_B64, GOOGLE_SERVICE_INFO_CONSOLE_B64 and
# GOOGLE_SERVICE_INFO_EMPLOYEES_B64. Compatible with macOS bash 3.2.
set -euo pipefail

write_plist() {
	local app="$1"
	local bundle_id="$2"
	local var_name="$3"
	local b64="$4"
	local dir="ios/Firebase/$bundle_id"
	local dest="$dir/GoogleService-Info.plist"
	local found_id=""

	rm -f "$dest"

	if [ -z "$b64" ]; then
		echo "::warning::$var_name is not set: $app sends no App Check proof on iPhone"
		return 0
	fi

	mkdir -p "$dir"
	if ! printf '%s' "$b64" | base64 --decode >"$dest" 2>/dev/null; then
		rm -f "$dest"
		echo "::error::$var_name could not be base64-decoded"
		exit 1
	fi

	if ! found_id="$("${PLUTIL:-/usr/bin/plutil}" -extract BUNDLE_ID raw -o - "$dest" 2>/dev/null)"; then
		rm -f "$dest"
		echo "::error::$var_name is not a valid plist with a BUNDLE_ID"
		exit 1
	fi

	if [ -z "$found_id" ] || [ "$found_id" != "$bundle_id" ]; then
		rm -f "$dest"
		echo "::error::$var_name BUNDLE_ID does not match $bundle_id"
		exit 1
	fi

	echo "iOS Firebase config: $app ($bundle_id)"
}

write_plist customer app.waddify GOOGLE_SERVICE_INFO_CUSTOMER_B64 "${GOOGLE_SERVICE_INFO_CUSTOMER_B64:-}"
write_plist console app.waddify.console GOOGLE_SERVICE_INFO_CONSOLE_B64 "${GOOGLE_SERVICE_INFO_CONSOLE_B64:-}"
write_plist employees app.waddify.employees GOOGLE_SERVICE_INFO_EMPLOYEES_B64 "${GOOGLE_SERVICE_INFO_EMPLOYEES_B64:-}"
