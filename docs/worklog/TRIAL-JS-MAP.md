# Worklog: TRIAL-JS-MAP — Google's map in the trial app on the free key

## Task and scope
- Task ID: TRIAL-JS-MAP
- Item IDs covered: none
- Allowed paths: `frontend/lib/core/maps/**`, `frontend/android/app/src/main/kotlin/**`, `frontend/trial/**`, `frontend/test/core/maps/**`, this file.
- Branch: `claude/trial-js-map`, on top of `claude/route-line`. **Trial builds only, not for merge.**

## Why
The free demo key does not work with the Maps SDK for Android, only with the Maps JavaScript API. Google's terms forbid showing its search, address and route results on another company's map. This branch draws Google's own map in an Android WebView, so a trial build needs no billing account.

## How to use it
1. Copy `frontend/trial/trial_map.html`, replace `__MAPS_KEY__` with the trial server's key on that server, without printing it, and serve the copy to the phone, for example at `http://<laptop>:<port>/trial-map`. Never commit, log or publish the filled copy.
2. Build with `--dart-define=TRIAL_MAP_URL=<that address>` and leave `MAPS_API_KEY` empty. Over plain HTTP the build must allow cleartext, as trial builds already need for the API.

## Decisions taken
- The key stays on the trial server and is never in the app or its build. Anyone who can open the page on that network can read it, so the page must stay on the local network.
- No plugin was added, so `pubspec.yaml` is untouched: a small WebView platform view does the work. Android only.
- The older `google.maps.Marker` is used because it accepts the app's colours and icons. Google calls it deprecated but still supports it.

## Changes per commit (message only — NO SHAs)
1. `feat(trial): Google's map in the trial app on the free key (not for merge)`

## Verification
- `make check` — PASS.
- The page ran in Chromium with Google's real JavaScript library and no key: markers, route line, move, fit, taps and camera events work.
- The Kotlin files compile against Android 14 and this Flutter version.

## Unverified
- No APK was built here and nothing ran on a phone.
- Google does not say whether a map load counts toward the 100 requests a day.

## Follow-ups / out-of-lane findings
- Delete this branch once a billing account gives a Maps SDK key.

## Open questions
- none
