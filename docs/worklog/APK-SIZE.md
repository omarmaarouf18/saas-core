# Worklog: APK-SIZE — phones-only APKs (no x86_64)

## Task and scope
- Task ID: APK-SIZE
- Item IDs covered: none
- Allowed paths (lane from the task prompt): the APK build and its docs and checks. The owner
  asked why the app grew after Shorebird, and then to drop x86_64 from the mobile build.
- Agent branch: claude/project-thread-uwuonr, created from logic-exploitation (4e35e0b3)

## Measured (waddify.apk, bytes)
| | before Shorebird (efbc3b4) | with Shorebird (5ec72c0) |
|---|---|---|
| universal | 61,831,782 | 68,746,384 |
| arm64-v8a | 22,116,704 | 24,541,722 |

- Growth of `libflutter.so` (Shorebird's engine, same Flutter version): arm64-v8a 2,262,464,
  armeabi-v7a 1,393,476, x86_64 2,671,984. That is 6.3 of the 6.9 MB.
- `libapp.so` grew by about 0.2 MB per ABI. That is our own Dart code: plain
  Flutter builds the same size from the same code.
- The x86_64 libraries are 24.6 MB of the 68.7 MB universal APK.

## Decisions taken
- `--target-platform android-arm,android-arm64` for the universal and the per-ABI APKs, and no
  x86_64 links in `app-release.json`.
- The Google Play bundle keeps x86_64: Play sends each device its own ABI only, so it costs a
  phone nothing.
- `--target-platform` leaves the plugins' x86_64 libraries in the APK. An x86_64 device would
  then install it as x86_64 and crash without `libflutter.so`, so `build.gradle.kts` drops
  them too, only in a build that leaves x86_64 out.
- Patches need no change: `shorebird patch` builds for the ABIs its release has.

## Changes per commit (message only — NO SHAs)
1. `build(APK-SIZE): release APKs for phones only, without x86_64`

## Verification
- Local builds of the customer app with plain Flutter 3.44.9:
  - universal APK: 40,474,671 bytes, only `arm64-v8a` and `armeabi-v7a` libraries
  - app bundle with the same flag (what `shorebird release` builds first): the same two ABIs
  - app bundle without the flag (the Play build): all three ABIs, complete
  - per-ABI APKs: the two ABIs only
- `bash scripts/test_apk_channel.sh`, `test_shorebird_release.sh` — PASS
- `make check` — PASS
- The website reads only `apk_url`, `version`, `build_date` and `size_mb` of `app-release.json`.

## Unverified
- `shorebird release android --target-platform` on GitHub: first run is the next release. The
  expected universal APK with Shorebird's engine is about 44 MB.
- A patch for a release without x86_64.

## Follow-ups / out-of-lane findings
- The per-ABI APKs also carry Shorebird's engine (2.3 MB on arm64) but can never get patches.

## Open questions
- none
