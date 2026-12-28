#!/usr/bin/env bash
#
# scripts/test_shorebird_release.sh: code push wiring of the mobile release
# (SHOREBIRD-1, frontend/docs/SHOREBIRD.md). Run by scripts/run_script_tests.sh.
# No `set -e`: a failing check must be reported, not abort the run.
set -uo pipefail

ROOT="$(git rev-parse --show-toplevel)"
WF="$ROOT/frontend/.github/workflows"
FASTFILE="$ROOT/frontend/fastlane/Fastfile"
MODE="$ROOT/frontend/tool/shorebird_mode.sh"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
fails=0

check() { # check <name> <condition result 0|1> <detail>
	if [ "$2" -eq 0 ]; then
		printf 'ok   %s\n' "$1"
	else
		printf 'FAIL %s: %s\n' "$1" "$3"
		fails=$((fails + 1))
	fi
}

# 1. shorebird_mode.sh: off without the file, on when complete, and an error
#    (never a silent plain build) in every state between.
A=11111111-1111-4111-8111-111111111111
B=22222222-2222-4222-8222-222222222222
C=33333333-3333-4333-8333-333333333333
project() { # project <console id> <flutter_version line>
	printf 'flutter:\n  assets:\n    - assets/fonts/\n    - shorebird.yaml\n' >"$TMP/pubspec.yaml"
	printf 'app_id: %s\nflavors:\n  customer: %s\n  console: %s\n  employees: %s\n%s\n' \
		"$A" "$A" "$1" "$C" "$2" >"$TMP/shorebird.yaml"
}
mode() { # mode <token> -> prints the outputs, returns the exit code
	: >"$TMP/out"
	(cd "$TMP" && SHOREBIRD_TOKEN="$1" FLUTTER_VERSION=3.44.9 GITHUB_OUTPUT="$TMP/out" bash "$MODE" >/dev/null 2>&1)
	local rc=$?
	cat "$TMP/out"
	return $rc
}
refused() { # refused <name>, for the project as it is now, with a token
	mode tok >/dev/null && r=1 || r=0
	check "$1" $r "accepted"
}
rm -f "$TMP/shorebird.yaml"
[ "$(mode '')" = enabled=false ]
check "no shorebird.yaml: plain build" $? "not off"
project "$B" 'flutter_version: 3.44.9'
[ "$(mode tok)" = enabled=true ]
check "complete setup: on" $? "not on"
mode '' >/dev/null && r=1 || r=0
check "shorebird.yaml without the token is refused" $r "accepted"
project "$B" ''
refused "missing flutter_version is refused"
project "$B" 'flutter_version: 3.50.4'
refused "another Flutter version is refused"
project "$A" 'flutter_version: 3.44.9'
refused "two flavors with one app ID are refused"
project '' 'flutter_version: 3.44.9'
refused "a flavor without an app ID is refused"
project "$B" 'flutter_version: 3.44.9'
printf 'flutter:\n  assets:\n    - assets/fonts/\n' >"$TMP/pubspec.yaml"
refused "shorebird.yaml outside the pubspec assets is refused"

# 2. The real setup, once shorebird.yaml is committed.
CI_FLUTTER="$(sed -nE "s/^ +flutter-version: '([^']+)'.*/\1/p" "$ROOT/.github/workflows/ci.yml" | sort -u)"
if [ -f "$ROOT/frontend/shorebird.yaml" ]; then
	(cd "$ROOT/frontend" && SHOREBIRD_TOKEN=x FLUTTER_VERSION="$CI_FLUTTER" GITHUB_OUTPUT=/dev/null bash "$MODE")
	check "frontend/shorebird.yaml is complete" $? "see the error above"
fi

# 3. One Flutter version everywhere.
for f in build-apk.yml store-testing.yml shorebird-patch.yml; do
	v="$(sed -nE "s/^  FLUTTER_VERSION: '([^']+)'.*/\1/p" "$WF/$f")"
	[ -n "$CI_FLUTTER" ] && [ "$v" = "$CI_FLUTTER" ]
	check "$f uses the Flutter version of ci.yml" $? "$f: '$v', ci.yml: '$CI_FLUTTER'"
done

# 4. A patch must have the defines of its release. fastlane builds the patches,
#    so build-apk.yml has to pass the same names.
names() { grep -oE -- '--dart-define=[A-Z_]+' "$1" | sort -u; }
[ -n "$(names "$FASTFILE")" ] && [ "$(names "$FASTFILE")" = "$(names "$WF/build-apk.yml")" ]
check "build-apk.yml and Fastfile pass the same dart defines" $? \
	"$(diff <(names "$FASTFILE") <(names "$WF/build-apk.yml") | tr '\n' ' ')"

# 5. The two channels must never make the same version: APK builds use the
#    multiples of 10, store builds the numbers between them.
grep -qF 'BUILD_NUMBER=$(( GITHUB_RUN_NUMBER * 10 ))' "$WF/build-apk.yml" &&
	grep -qF 'GITHUB_RUN_NUMBER * 10 + GITHUB_RUN_ATTEMPT' "$WF/store-testing.yml" &&
	grep -qF '[ $(( OFFSET % 10 )) -eq 0 ]' "$WF/store-testing.yml"
check "APK and store build numbers cannot meet" $? "numbering changed"

# 6. What stopped the first three builds with Shorebird on.
grep -q 'android:name="android.permission.INTERNET"' "$ROOT/frontend/android/app/src/main/AndroidManifest.xml"
check "the main AndroidManifest.xml has INTERNET" $? "shorebird release android refuses the project"

for f in build-apk.yml store-testing.yml; do
	[ "$(grep -c 'uses: shorebirdtech/setup-shorebird@' "$WF/$f")" -eq "$(grep -c 'run: shorebird flutter path --install$' "$WF/$f")" ]
	check "$f installs Shorebird's Flutter right after the CLI" $? "the first 'flutter' command would fail"
done

XCODE_MIN="$(sed -nE 's/^.*IPHONEOS_DEPLOYMENT_TARGET = ([0-9.]+);.*/\1/p' "$ROOT/frontend/ios/Runner.xcodeproj/project.pbxproj" | sort -u)"
[ -n "$XCODE_MIN" ] && grep -qx "MIN_IOS = '$XCODE_MIN'" "$ROOT/frontend/ios/Podfile"
check "Podfile and Runner.xcodeproj have one iOS minimum" $? "Runner.xcodeproj: '$XCODE_MIN'"

if [ "$fails" -ne 0 ]; then
	printf '%d check(s) failed\n' "$fails"
	exit 1
fi
echo "all shorebird release checks passed"
