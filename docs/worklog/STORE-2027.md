# Worklog: STORE-2027 — store rules that start in 2027 (issue #64)

## Task and scope
- Task ID: STORE-2027
- Item IDs covered: issue #64
- Allowed paths (lane from the task prompt): the issue names `frontend/android`, `frontend/ios` and `frontend/.github/workflows/store-testing.yml`. Also touched, needs the owner's grant: the hot paths `.github/workflows/ci.yml` and `regen-goldens.yml` (Flutter pin only).
- Agent branch: `claude/store-2027`, created from `logic-exploitation`

## Decisions taken
- The rules were read again on the official pages on 2026-12-25. The table is in `frontend/docs/STORE_TESTING.md` §6.
- Flutter 3.44.6 cannot build iOS with Xcode 27 (flutter/188346, fixed in 3.44.8), so the pin moves to 3.44.9 everywhere at once. Same Dart, same `pubspec.lock`, no golden changed.
- The iOS job uses GitHub's `xcode-27` runner image. `macos-15` and `macos-26` have no Xcode 27.
- One privacy manifest for the three apps (one Xcode target): the union of what they collect.
- No R8 setting added: the Flutter Gradle plugin already turns it on for release builds.
- Target API 37 is not set: Flutter 3.50 still targets 36, and it belongs with the location button (#62).

## Changes per commit (message only — NO SHAs)
1. `fix(app): keep the three apps usable on foldables, tablets and split screen (#64)`
2. `build(ios): Xcode 27, Flutter 3.44.9 and the privacy manifest (#64)`

### Found and fixed
- On a landscape phone the fixed 250 px map left the courier's current task no height: the price offer and the order details could not be reached. The map now shrinks on short windows.

### Unrelated shared-widget fix
- `qdMapHeight` added to `lib/ui/components/qd_map_overlay.dart`; existing widgets there are unchanged.

## Verification
- `make check` on commit 1 (Flutter 3.44.9): PASS, 1544 Flutter tests with the goldens.
- `make check` (full gate) on commit 2: result in the pull request.
- Every golden test page (228 cases) rendered at 884x884, 1024x768, 411x658, 800x360 and 360x400: no layout error. The failures at the two short sizes were test taps on content that has to be scrolled to first.
- `flutter build appbundle --release --flavor customer` (arm64, debug key, Flutter 3.44.9): built. DEX 1.92 + 0.20 MB; `r8.json` reports 10.49% not obfuscated, 11.82% not optimized, 10.44% not shrunk. The other two flavors share this native code and were not built.
- `actionlint` on `store-testing.yml`: only complaint is that its own list does not know the `xcode-27` label; the label is in the actions/runner-images README.
- `PrivacyInfo.xcprivacy` parses with Python `plistlib`.

## Unverified
- iOS build, archive and upload with Xcode 27: no macOS here. The first run of `store-testing.yml` shows it.
- Emulator or real foldable: not available here. Widget tests cover sizes and kept state, not the Android side of `configChanges`.
- Some data type names in the privacy manifest (Name, PhysicalAddress, EmailsOrTextMessages, CustomerSupport, OtherUserContent, PurchaseHistory) were not confirmed on a page we could read; Xcode's privacy report shows a wrong one.
- Memory on real devices (Android vitals needs a Play release).

## Follow-ups / out-of-lane findings
- `pubspec.yaml` still says "we pin 3.44.6" in a comment (hot path, left alone).
- On very short windows the address picker's title covers part of the pin; its tip stays visible.

## Open questions
- none
