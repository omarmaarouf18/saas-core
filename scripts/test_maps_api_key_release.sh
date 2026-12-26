#!/usr/bin/env bash
#
# scripts/test_maps_api_key_release.sh — verifies MAPS_API_KEY wiring and
# fail-closed guards across mobile release workflows and Fastlane (MAPS-CI).
#
# Automatically discovered by scripts/run_script_tests.sh (`find scripts -maxdepth 1 -name "test_*.sh"`).
# No `set -e`: every assertion must report via check().
set -uo pipefail

ROOT="$(git rev-parse --show-toplevel)"
APK_WF="${APK_WORKFLOW:-$ROOT/frontend/.github/workflows/build-apk.yml}"
STORE_WF="${STORE_WORKFLOW:-$ROOT/frontend/.github/workflows/store-testing.yml}"
FASTFILE="${FASTFILE_PATH:-$ROOT/frontend/fastlane/Fastfile}"
fails=0

check() { # check <name> <condition result 0|1> <detail>
	if [ "$2" -eq 0 ]; then
		printf 'ok   %s\n' "$1"
	else
		printf 'FAIL %s: %s\n' "$1" "$3"
		fails=$((fails + 1))
	fi
}

GUARD_MSG='MAPS_API_KEY secret is not set; release builds would show "Map unavailable"'

# 1. build-apk.yml: guard before build, env carries MAPS_API_KEY, every release flutter build gets --dart-define=MAPS_API_KEY.
grep -qF "$GUARD_MSG" "$APK_WF"
check "build-apk.yml has fail-closed MAPS_API_KEY guard message" $? "guard message missing in $APK_WF"

python3 - "$APK_WF" "$GUARD_MSG" <<'PY'
import sys

wf_path, guard_msg = sys.argv[1], sys.argv[2]
text = open(wf_path, encoding="utf-8").read()
lines = text.splitlines()

guard_idx = next((i for i, l in enumerate(lines) if guard_msg in l), -1)
build_step_idx = next((i for i, l in enumerate(lines) if "- name: Build Release APKs" in l), -1)
assert guard_idx != -1 and build_step_idx != -1 and guard_idx < build_step_idx, (
    f"guard (line {guard_idx + 1}) must appear before Build Release APKs step (line {build_step_idx + 1})"
)

step_block = "\n".join(lines[build_step_idx:])
assert "MAPS_API_KEY: ${{ secrets.MAPS_API_KEY }}" in step_block, (
    "Build Release APKs step env missing MAPS_API_KEY"
)
assert '--dart-define=MAPS_API_KEY="${MAPS_API_KEY}"' in step_block, (
    'DEFINES missing --dart-define=MAPS_API_KEY="${MAPS_API_KEY}"'
)

build_lines = [l.strip() for l in lines if "flutter build" in l]
assert len(build_lines) >= 2, f"expected >=2 flutter build commands in build-apk.yml, found {len(build_lines)}"
for bl in build_lines:
    assert '"${DEFINES[@]}"' in bl or "--dart-define=MAPS_API_KEY" in bl, (
        f"flutter build command missing MAPS_API_KEY define: {bl}"
    )

for i, l in enumerate(lines, 1):
    s = l.strip()
    if s.startswith("echo ") and "MAPS_API_KEY" in s and guard_msg not in s and "is not set" not in s:
        raise AssertionError(f"line {i} may echo MAPS_API_KEY value: {s}")
PY
check "build-apk.yml exports MAPS_API_KEY in build step, passes define to every flutter build, and never prints key" $? "failed build-apk.yml structure check"

# 2. store-testing.yml: guard before both Android & iOS store build steps, and both pass MAPS_API_KEY in env.
guard_count="$(grep -cF "$GUARD_MSG" "$STORE_WF" || true)"
check "store-testing.yml has fail-closed guard for both android and ios" "$([ "$guard_count" -ge 2 ] && echo 0 || echo 1)" "found $guard_count guard(s)"

python3 - "$STORE_WF" "$GUARD_MSG" <<'PY'
import sys

wf_path, guard_msg = sys.argv[1], sys.argv[2]
lines = open(wf_path, encoding="utf-8").read().splitlines()

def check_job(start_marker, end_marker, build_step_marker, fastlane_cmd):
    start = next((i for i, l in enumerate(lines) if start_marker in l), -1)
    end = next((i for i, l in enumerate(lines[start + 1:], start + 1) if end_marker and end_marker in l), len(lines))
    assert start != -1, f"missing section {start_marker}"
    sub = lines[start:end]
    g = next((i for i, l in enumerate(sub) if guard_msg in l), -1)
    b = next((i for i, l in enumerate(sub) if build_step_marker in l), -1)
    assert g != -1 and b != -1 and g < b, (
        f"{start_marker}: guard ({g}) must appear before {build_step_marker} ({b})"
    )
    build_block = "\n".join(sub[b:])
    assert "MAPS_API_KEY: ${{ secrets.MAPS_API_KEY }}" in build_block, (
        f"{build_step_marker} missing MAPS_API_KEY in env"
    )
    assert fastlane_cmd in build_block, f"{build_step_marker} missing {fastlane_cmd}"

check_job("  android:", "  ios:", "name: Build AABs and upload to the internal track", "bundle exec fastlane android internal")
check_job("  ios:", "", "name: Build IPAs and upload to TestFlight", "bundle exec fastlane ios internal")
PY
check "store-testing.yml passes MAPS_API_KEY in android and ios build steps after fail-closed guards" $? "failed store-testing.yml check"

# 3. Fastfile: dart-define, user_error! guard, and iOS native xcargs.
grep -qF -- '--dart-define=MAPS_API_KEY=' "$FASTFILE"
check "Fastfile flutter_args passes --dart-define=MAPS_API_KEY" $? "missing dart-define in $FASTFILE"

grep -qF 'ENV["MAPS_API_KEY"]' "$FASTFILE"
check "Fastfile reads ENV[\"MAPS_API_KEY\"]" $? "missing ENV[\"MAPS_API_KEY\"] in $FASTFILE"

grep -qF 'MAPS_API_KEY is not set' "$FASTFILE"
check "Fastfile checks MAPS_API_KEY via user_error! \"is not set\" guard" $? "missing user_error! guard in $FASTFILE"

grep -qE 'xcargs:.*MAPS_API_KEY=' "$FASTFILE"
check "Fastfile iOS build_app passes MAPS_API_KEY native build setting via xcargs" $? "missing xcargs MAPS_API_KEY in $FASTFILE"

# 4. The guard steps themselves: closed by default, open only for the exact opt-in.
guard_run() { # guard_run <workflow> <key> <opt-in> -> exit codes of its guard steps
	python3 - "$1" <<'PY' | MAPS_API_KEY="$2" ALLOW_BUILD_WITHOUT_MAPS="$3" bash >/dev/null 2>&1
import re, sys
text = open(sys.argv[1], encoding="utf-8").read()
steps = re.findall(r"- name: Require Maps API key\n.*?run: \|\n(.*?)\n\n", text, re.S)
assert steps
for s in steps:
    print("(\n" + s + "\n) || exit 1")
PY
}
for wf in "$APK_WF" "$STORE_WF"; do
	name="$(basename "$wf")"
	guard_run "$wf" "" "" && r=1 || r=0
	check "$name stops without a key" $r "guard let an empty key through"
	guard_run "$wf" "" "yes" && r=1 || r=0
	check "$name accepts only the exact opt-in 'true'" $r "guard accepted 'yes'"
	guard_run "$wf" "" "true"
	check "$name builds without a map when opted in" $? "guard refused the opt-in"
	guard_run "$wf" "k" ""
	check "$name builds with a key" $? "guard refused a key"
done

if [ "$fails" -ne 0 ]; then
	printf '%d check(s) failed\n' "$fails"
	exit 1
fi
echo "all MAPS_API_KEY release checks passed"
