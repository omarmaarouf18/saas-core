#!/usr/bin/env bash
# scripts/test_ios_location_usage.sh — check iOS location usage texts and
# UIBackgroundModes in Info.plist (IOS-LOCATION).
# Usage: bash scripts/test_ios_location_usage.sh [path/to/Info.plist]
# geolocator_apple calls requestAlwaysAuthorization, so App Store Connect warns
# (ITMS-90683) unless NSLocationAlwaysAndWhenInUseUsageDescription is set next
# to NSLocationWhenInUseUsageDescription. Background location must stay off.
set -uo pipefail

if [ $# -ge 1 ]; then
	PLIST="$1"
else
	PLIST="$(git rev-parse --show-toplevel)/frontend/ios/Runner/Info.plist"
fi

python3 - "$PLIST" <<'PY'
import plistlib, sys

plist_path, fails = sys.argv[1], 0

def check(name, ok, detail=""):
    global fails
    if ok:
        print(f"ok   {name}")
    else:
        print(f"FAIL {name}: {detail}")
        fails += 1

try:
    with open(plist_path, "rb") as f:
        data = plistlib.load(f)
except Exception as exc:
    check("plist is readable and valid", False, f"{plist_path}: {exc}")
    sys.exit(1)
if not isinstance(data, dict):
    check("plist is readable and valid", False, f"root is {type(data).__name__}, expected dict")
    sys.exit(1)
check("plist is readable and valid", True)

for key in ("NSLocationWhenInUseUsageDescription", "NSLocationAlwaysAndWhenInUseUsageDescription"):
    val = data.get(key)
    ok = isinstance(val, str) and bool(val.strip())
    detail = "missing" if key not in data else ("not a string" if not isinstance(val, str) else "blank")
    check(f"{key} is non-blank", ok, detail)

modes = data.get("UIBackgroundModes")
if modes is None:
    modes_ok, modes_detail = True, ""
elif not isinstance(modes, list):
    modes_ok, modes_detail = False, f"expected array, got {type(modes).__name__}"
else:
    has_loc = any(isinstance(m, str) and m.strip() == "location" for m in modes)
    modes_ok, modes_detail = not has_loc, "contains 'location'"
check("UIBackgroundModes does not contain location", modes_ok, modes_detail)

if fails:
    print(f"{fails} check(s) failed")
    sys.exit(1)
print("all ios location usage checks passed")
PY
