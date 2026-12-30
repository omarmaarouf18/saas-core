#!/usr/bin/env bash
#
# scripts/test_ios_firebase_config.sh: iOS Firebase config build script,
# CI script, Xcode phase, workflows, .gitignore and Info.plist (APP-CHECK).
# Run by scripts/run_script_tests.sh.
# No `set -e`: a failing check must be reported, not abort the run.
set -uo pipefail

ROOT="$(git rev-parse --show-toplevel)"
BUILD_SCRIPT="$ROOT/frontend/ios/firebase_config.sh"
CI_SCRIPT="$ROOT/frontend/tool/ios_firebase_config.sh"
PBXPROJ="$ROOT/frontend/ios/Runner.xcodeproj/project.pbxproj"
WF="$ROOT/frontend/.github/workflows"
INFO_PLIST="$ROOT/frontend/ios/Runner/Info.plist"
GITIGNORE="$ROOT/frontend/.gitignore"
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

# Fake plutil for Linux: accepts "-extract KEY raw -o - FILE" and prints an
# error on stdout on failure, matching macOS plutil's behaviour.
PLUTIL="$TMP/plutil"
cat >"$PLUTIL" <<'PY'
#!/usr/bin/env python3
import plistlib
import sys

if (
    len(sys.argv) != 7
    or sys.argv[1] != "-extract"
    or sys.argv[3] != "raw"
    or sys.argv[4] != "-o"
    or sys.argv[5] != "-"
):
    print("bad arguments")
    sys.exit(1)

key, path = sys.argv[2], sys.argv[6]
try:
    with open(path, "rb") as f:
        data = plistlib.load(f)
    if not isinstance(data, dict) or key not in data:
        print(f"Could not extract value, error: No value at key: {key}")
        sys.exit(1)
    print(data[key])
except Exception as e:
    print(f"{path}: {e}")
    sys.exit(1)
PY
chmod +x "$PLUTIL"

MARKER="API-KEY-MARKER-DO-NOT-LEAK"
make_plist() { # make_plist <path> <bundle_id>
	python3 - "$1" "$2" "$MARKER" <<'PY'
import os
import plistlib
import sys

path, bundle_id, marker = sys.argv[1], sys.argv[2], sys.argv[3]
os.makedirs(os.path.dirname(path), exist_ok=True)
with open(path, "wb") as f:
    plistlib.dump({"BUNDLE_ID": bundle_id, "API_KEY": marker}, f)
PY
}

b64_file() {
	python3 -c 'import base64, sys; print(base64.b64encode(open(sys.argv[1], "rb").read()).decode("ascii"), end="")' "$1"
}

# 1. Build script (frontend/ios/firebase_config.sh)
SRC_DIR="$TMP/src root"
BUILD_DIR="$TMP/build dir"
RES_PATH="Runner.app"
DEST="$BUILD_DIR/$RES_PATH/GoogleService-Info.plist"

run_build() { # run_build <bundle_id>
	SRCROOT="$SRC_DIR" \
		PRODUCT_BUNDLE_IDENTIFIER="$1" \
		TARGET_BUILD_DIR="$BUILD_DIR" \
		UNLOCALIZED_RESOURCES_FOLDER_PATH="$RES_PATH" \
		PLUTIL="$PLUTIL" \
		sh "$BUILD_SCRIPT" >"$TMP/out" 2>&1
}

mkdir -p "$BUILD_DIR/$RES_PATH"
printf 'stale\n' >"$DEST"
run_build app.waddify
rc=$?
lines="$(wc -l <"$TMP/out" | tr -d ' ')"
[ "$rc" -eq 0 ] && [ "$lines" -eq 1 ] && grep -q '^warning:' "$TMP/out" && [ ! -e "$DEST" ]
check "build script: missing plist warns once, exits 0, deletes stale copy" $? "$(cat "$TMP/out")"

make_plist "$SRC_DIR/Firebase/app.waddify/GoogleService-Info.plist" app.waddify
run_build app.waddify
rc=$?
[ "$rc" -eq 0 ] && cmp -s "$SRC_DIR/Firebase/app.waddify/GoogleService-Info.plist" "$DEST"
check "build script: good plist copied byte for byte (path with space)" $? "$(cat "$TMP/out")"
! grep -qF "$MARKER" "$TMP/out"
check "build script: good run does not leak plist contents" $? "marker found in output"

make_plist "$SRC_DIR/Firebase/app.waddify/GoogleService-Info.plist" app.waddify.wrong
run_build app.waddify
rc=$?
[ "$rc" -ne 0 ] && grep -q '^error:' "$TMP/out" && [ ! -e "$DEST" ] &&
	! grep -qF "$MARKER" "$TMP/out" && ! grep -qF "app.waddify.wrong" "$TMP/out"
check "build script: wrong BUNDLE_ID errors, deletes stale copy, no leak" $? "$(cat "$TMP/out")"

mkdir -p "$BUILD_DIR/$RES_PATH"
printf 'stale\n' >"$DEST"
printf 'not a plist %s\n' "$MARKER" >"$SRC_DIR/Firebase/app.waddify/GoogleService-Info.plist"
run_build app.waddify
rc=$?
[ "$rc" -ne 0 ] && grep -q '^error:' "$TMP/out" && [ ! -e "$DEST" ] && ! grep -qF "$MARKER" "$TMP/out"
check "build script: garbage plist errors, deletes stale copy, no leak" $? "$(cat "$TMP/out")"

# 2. CI script (frontend/tool/ios_firebase_config.sh)
make_plist "$TMP/p_customer.plist" app.waddify
make_plist "$TMP/p_console.plist" app.waddify.console
make_plist "$TMP/p_employees.plist" app.waddify.employees
make_plist "$TMP/p_wrong.plist" app.waddify.wrong

B64_CUSTOMER="$(b64_file "$TMP/p_customer.plist")"
B64_CONSOLE="$(b64_file "$TMP/p_console.plist")"
B64_EMPLOYEES="$(b64_file "$TMP/p_employees.plist")"
B64_WRONG="$(b64_file "$TMP/p_wrong.plist")"

CI_DIR="$TMP/ci_root"
mkdir -p "$CI_DIR"
run_ci() { # run_ci <customer_b64> <console_b64> <employees_b64>
	(
		cd "$CI_DIR" &&
		PLUTIL="$PLUTIL" \
		GOOGLE_SERVICE_INFO_CUSTOMER_B64="$1" \
		GOOGLE_SERVICE_INFO_CONSOLE_B64="$2" \
		GOOGLE_SERVICE_INFO_EMPLOYEES_B64="$3" \
		bash "$CI_SCRIPT"
	) >"$TMP/out" 2>&1
}

run_ci "$B64_CUSTOMER" "$B64_CONSOLE" "$B64_EMPLOYEES"
rc=$?
[ "$rc" -eq 0 ] &&
	cmp -s "$TMP/p_customer.plist" "$CI_DIR/ios/Firebase/app.waddify/GoogleService-Info.plist" &&
	cmp -s "$TMP/p_console.plist" "$CI_DIR/ios/Firebase/app.waddify.console/GoogleService-Info.plist" &&
	cmp -s "$TMP/p_employees.plist" "$CI_DIR/ios/Firebase/app.waddify.employees/GoogleService-Info.plist" &&
	grep -q 'customer' "$TMP/out" && grep -q 'console' "$TMP/out" && grep -q 'employees' "$TMP/out"
check "CI script: writes all three plists and names each app" $? "$(cat "$TMP/out")"
! grep -qF "$MARKER" "$TMP/out"
check "CI script: good run does not leak plist contents" $? "marker found in output"

run_ci "$B64_CUSTOMER" "" "$B64_EMPLOYEES"
rc=$?
[ "$rc" -eq 0 ] &&
	grep -q '^::warning::.*GOOGLE_SERVICE_INFO_CONSOLE_B64' "$TMP/out" &&
	[ ! -e "$CI_DIR/ios/Firebase/app.waddify.console/GoogleService-Info.plist" ] &&
	cmp -s "$TMP/p_customer.plist" "$CI_DIR/ios/Firebase/app.waddify/GoogleService-Info.plist" &&
	cmp -s "$TMP/p_employees.plist" "$CI_DIR/ios/Firebase/app.waddify.employees/GoogleService-Info.plist" &&
	! grep -qF "$MARKER" "$TMP/out"
check "CI script: missing secret warns, deletes stale file, writes others" $? "$(cat "$TMP/out")"

run_ci "$B64_CUSTOMER" "!!!not-valid-base64!!!" "$B64_EMPLOYEES"
rc=$?
[ "$rc" -ne 0 ] &&
	grep -q '^::error::.*GOOGLE_SERVICE_INFO_CONSOLE_B64' "$TMP/out" &&
	[ ! -e "$CI_DIR/ios/Firebase/app.waddify.console/GoogleService-Info.plist" ] &&
	! grep -qF "$MARKER" "$TMP/out"
check "CI script: invalid base64 errors, removes file, no leak" $? "$(cat "$TMP/out")"

run_ci "$B64_CUSTOMER" "$B64_WRONG" "$B64_EMPLOYEES"
rc=$?
[ "$rc" -ne 0 ] &&
	grep -q '^::error::.*GOOGLE_SERVICE_INFO_CONSOLE_B64' "$TMP/out" &&
	[ ! -e "$CI_DIR/ios/Firebase/app.waddify.console/GoogleService-Info.plist" ] &&
	! grep -qF "$MARKER" "$TMP/out" && ! grep -qF "app.waddify.wrong" "$TMP/out"
check "CI script: wrong BUNDLE_ID errors, removes file, no leak" $? "$(cat "$TMP/out")"

# 3. Xcode project (frontend/ios/Runner.xcodeproj/project.pbxproj)
python3 - "$PBXPROJ" >"$TMP/py_out" 2>&1 <<'PY'
import re
import sys

text = open(sys.argv[1], encoding="utf-8").read()

m_sec = re.search(
    r"/\* Begin PBXShellScriptBuildPhase section \*/(.*?)/\* End PBXShellScriptBuildPhase section \*/",
    text,
    re.S,
)
assert m_sec, "PBXShellScriptBuildPhase section not found"
phases = re.findall(
    r"\t\t([0-9A-F]{24}) /\* ([^*]+) \*/ = \{(.*?)\n\t\t\};",
    m_sec.group(1),
    re.S,
)
fc = [
    (pid, name.strip(), body)
    for pid, name, body in phases
    if name.strip() == "Firebase config" or 'name = "Firebase config";' in body
]
assert len(fc) == 1, f"expected 1 Firebase config phase, found {len(fc)}"
fc_id, fc_comment, fc_body = fc[0]
assert fc_comment == "Firebase config", f"unexpected phase comment: {fc_comment}"
assert 'name = "Firebase config";' in fc_body, 'missing name = "Firebase config";'
assert "alwaysOutOfDate = 1;" in fc_body, "missing alwaysOutOfDate = 1;"
assert "shellPath = /bin/sh;" in fc_body, "missing shellPath = /bin/sh;"
assert "firebase_config.sh" in fc_body, "shellScript does not run firebase_config.sh"

defs = re.findall(r"^\t\t([0-9A-F]{24})\b[^\n]* = \{", text, re.M)
assert defs.count(fc_id) == 1, f"ID {fc_id} defined {defs.count(fc_id)} times"
assert len(defs) == len(set(defs)), "duplicate object IDs in project.pbxproj"

m_targets = re.search(
    r"/\* Begin PBXNativeTarget section \*/(.*?)/\* End PBXNativeTarget section \*/",
    text,
    re.S,
)
assert m_targets, "PBXNativeTarget section not found"
targets = re.findall(
    r"\t\t([0-9A-F]{24}) /\* ([^*]+) \*/ = \{(.*?)\n\t\t\};",
    m_targets.group(1),
    re.S,
)
by_name = {name.strip(): body for _, name, body in targets}
assert "Runner" in by_name and "RunnerTests" in by_name, "Runner or RunnerTests target missing"

def phase_list(body):
    m = re.search(r"buildPhases = \((.*?)\);", body, re.S)
    assert m, "buildPhases not found"
    return [(pid, n.strip()) for pid, n in re.findall(r"([0-9A-F]{24}) /\* ([^*]+) \*/", m.group(1))]

runner_phases = phase_list(by_name["Runner"])
runner_ids = [pid for pid, _ in runner_phases]
runner_names = [n for _, n in runner_phases]
assert runner_ids.count(fc_id) == 1, f"Firebase config appears {runner_ids.count(fc_id)} times in Runner"
idx_res = runner_names.index("Resources")
idx_fc = runner_ids.index(fc_id)
idx_thin = runner_names.index("Thin Binary")
assert idx_res < idx_fc < idx_thin, (
    f"wrong order in Runner: Resources={idx_res}, Firebase config={idx_fc}, Thin Binary={idx_thin}"
)

tests_ids = [pid for pid, _ in phase_list(by_name["RunnerTests"])]
assert fc_id not in tests_ids, "Firebase config must not be in RunnerTests"
PY
check "project.pbxproj has unique Firebase config phase in Runner only" $? "$(cat "$TMP/py_out")"

# 4. Workflows (store-testing.yml and shorebird-patch.yml)
for wf_name in store-testing.yml shorebird-patch.yml; do
	python3 - "$WF/$wf_name" >"$TMP/py_out" 2>&1 <<'PY'
import re
import sys

path = sys.argv[1]
text = open(path, encoding="utf-8").read()

m_ios = re.search(r"^  ios:\n(.*?)(?=^  [A-Za-z0-9_-]+:\n|\Z)", text, re.M | re.S)
assert m_ios, f"{path}: ios job not found"
ios_job = m_ios.group(1)

steps = re.split(r"(?m)^      - ", ios_job)[1:]
cfg_idx = None
fastlane_idx = None
for i, step in enumerate(steps):
    if "run: bash tool/ios_firebase_config.sh" in step:
        cfg_idx = i
        for secret in (
            "GOOGLE_SERVICE_INFO_CUSTOMER_B64",
            "GOOGLE_SERVICE_INFO_CONSOLE_B64",
            "GOOGLE_SERVICE_INFO_EMPLOYEES_B64",
        ):
            assert f"{secret}: ${{{{ secrets.{secret} }}}}" in step, (
                f"{path}: missing secret {secret} in Firebase config step"
            )
    if "bundle exec fastlane ios" in step and fastlane_idx is None:
        fastlane_idx = i

assert cfg_idx is not None, f"{path}: no step runs bash tool/ios_firebase_config.sh in ios job"
assert fastlane_idx is not None, f"{path}: no fastlane ios step found"
assert cfg_idx < fastlane_idx, (
    f"{path}: Firebase config step ({cfg_idx}) is not before fastlane ({fastlane_idx})"
)
PY
	check "$wf_name runs ios_firebase_config.sh before fastlane with all 3 secrets" $? "$(cat "$TMP/py_out")"
done

# 5. .gitignore and Info.plist
grep -qx '/ios/Firebase/' "$GITIGNORE" &&
	git -C "$ROOT" check-ignore -q frontend/ios/Firebase/app.waddify/GoogleService-Info.plist
check "frontend/.gitignore ignores /ios/Firebase/" $? "not ignored"

python3 - "$INFO_PLIST" >"$TMP/py_out" 2>&1 <<'PY'
import plistlib
import sys

with open(sys.argv[1], "rb") as f:
    data = plistlib.load(f)
assert data.get("FirebaseMessagingAutoInitEnabled") is False, (
    f"expected False, got {data.get('FirebaseMessagingAutoInitEnabled')!r}"
)
PY
check "Info.plist sets FirebaseMessagingAutoInitEnabled to false" $? "$(cat "$TMP/py_out")"

if [ "$fails" -ne 0 ]; then
	printf '%d check(s) failed\n' "$fails"
	exit 1
fi
echo "all iOS Firebase config checks passed"
