# Worklog: IOS-LOCATION — add missing iOS Always-and-When-In-Use location text

## Task and scope
- Task ID: IOS-LOCATION
- Item IDs covered: none
- Allowed paths (lane from the task prompt): `frontend/ios/Runner/Info.plist`, `scripts/test_ios_location_usage.sh`, `docs/worklog/IOS-LOCATION.md`
- Agent branch: `agent/IOS-LOCATION-always-usage-text`, from the integration branch with PR 142 in it

## Decisions taken
- Added `NSLocationAlwaysAndWhenInUseUsageDescription` right before `NSLocationWhenInUseUsageDescription` in the shared `Info.plist`, with no `UIBackgroundModes` change. geolocator_apple 2.3.14 asks for "always" only when the "when in use" text is absent, so users see no new request.
- Implemented `scripts/test_ios_location_usage.sh` using python3 `plistlib` so missing/unparseable plists, blank location texts, and background `location` mode all fail.

## Changes per commit (message only — NO SHAs)
- fix(ios): add the location text that App Store Connect asks for

## Verification
- `scripts/test_ios_location_usage.sh` passes on the new `Info.plist` and fails on the old one, a blank text, a background `location` mode, a broken file and a missing file.
- `shellcheck` on the script; full `make check`.

## Unverified
- That the warning is gone: only the next upload to App Store Connect shows it.
- No iOS build was made on this machine.

## Follow-ups / out-of-lane findings
- Native iOS change (`Info.plist`): it needs a new store build and cannot go out as a Shorebird patch.

## Open questions
- none
