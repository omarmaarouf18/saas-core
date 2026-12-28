# Local Development Setup — Google Maps & Geo Services

This guide explains how to run and test Google Maps, server-proxied address search (`/users/geo/*`), and road-distance pricing locally across all three Waddify apps.

See also: [ADR-0032](https://github.com/omarmaarouf18/saas-core/blob/main/docs/adr/0032-google-maps-platform.md) and [frontend/README.md](../README.md).

---

## 1. Two-Key Architecture (Binding)

| Key | Env / Flag Name | Used By | Allowed Google APIs |
| :--- | :--- | :--- | :--- |
| **Mobile App Key** | `MAPS_API_KEY` | Flutter Android & iOS builds | **Maps SDK for Android** and **Maps SDK for iOS** only (restricted by app ID + signing SHA-1 / iOS bundle ID) |
| **Server Key** | `GOOGLE_MAPS_SERVER_KEY` | `services/user-service` backend | **Places API (New)**, **Geocoding API**, and **Routes API** (`ComputeRoute`) |

> **Never** pass `GOOGLE_MAPS_SERVER_KEY` to Flutter (`--dart-define` or native manifests), and never enable Places, Geocoding, or Routes on `MAPS_API_KEY`.

---

## 2. Backend Setup (`services/user-service`)

`services/user-service` reads `GOOGLE_MAPS_SERVER_KEY` at startup (`internal/config/config.go`).

```bash
export GOOGLE_MAPS_SERVER_KEY="YOUR_RESTRICTED_SERVER_KEY"
```

What happens when `GOOGLE_MAPS_SERVER_KEY` is **unset / empty**:
- `/users/geo/autocomplete`, `/users/geo/place`, and `/users/geo/reverse` return HTTP `503` with `error_code: "geo_unavailable"`. The app falls back to manual address typing without blocking booking.
- `POST /users/jobs/quote` and authoritative trip pricing fall back to `straight-line distance × 1.3` (`distance_source = "estimate"`) and log:
  ```text
  [USER] Routes API fallback to 1.3x straight-line estimate (reason=unavailable)
  ```
  at most once per minute per failure reason (`unavailable`, `timeout`, `rate-limited`, `upstream`).

---

## 3. Running Android Locally (All Three Flavors)

Android reads `MAPS_API_KEY` in two places during build:
1. **Native manifest placeholder** (`frontend/android/app/build.gradle.kts`): reads Gradle property `-PMAPS_API_KEY=...` first, then environment variable `MAPS_API_KEY`, defaulting to `""`.
2. **Dart compile-time define** (`frontend/lib/core/maps/app_map.dart`): reads `String.fromEnvironment('MAPS_API_KEY')`.

Pass **both** when running locally so the native Google Maps view initializes AND Dart renders the map instead of `"Map unavailable"`.

### Option A: Export `MAPS_API_KEY` once in your shell

```bash
cd frontend
export MAPS_API_KEY="YOUR_ANDROID_MAPS_SDK_KEY"

# Customer app (Waddify — app.waddify)
flutter run --flavor customer \
  --dart-define=APP_CLIENT=customer \
  --dart-define=MAPS_API_KEY="$MAPS_API_KEY"

# Owner app (Waddify Console — app.waddify.console)
flutter run --flavor console \
  --dart-define=APP_CLIENT=console \
  --dart-define=MAPS_API_KEY="$MAPS_API_KEY"

# Courier app (Waddify Employees — app.waddify.employees)
flutter run --flavor employees \
  --dart-define=APP_CLIENT=employees \
  --dart-define=MAPS_API_KEY="$MAPS_API_KEY"
```

### Option B: Pass Gradle property inline + `--dart-define`

```bash
flutter run --flavor customer \
  --dart-define=APP_CLIENT=customer \
  --dart-define=MAPS_API_KEY="YOUR_ANDROID_MAPS_SDK_KEY" \
  -PMAPS_API_KEY="YOUR_ANDROID_MAPS_SDK_KEY"
```

Add `--dart-define=API_BASE_URL=https://10.0.2.2:8080/api/v1` (or your local gateway URL / `adb reverse` setup; see [CONNECTING_TO_BACKEND.md](../CONNECTING_TO_BACKEND.md)) when pointing at a local backend.

---

## 4. Running iOS Locally (All Three Schemes/Configurations)

On iOS (macOS + Xcode):
1. `frontend/ios/Runner/Info.plist` reads `MAPS_API_KEY` -> `$(MAPS_API_KEY)` build setting, and `AppDelegate.swift` calls `GMSServices.provideAPIKey(...)` when non-empty and expanded.
2. Dart reads `--dart-define=MAPS_API_KEY=...`.

Set `MAPS_API_KEY` in Xcode **Runner -> Build Settings -> User-Defined (`+`) -> `MAPS_API_KEY`** (or pass it via `xcodebuild` / `fastlane` `xcargs: "MAPS_API_KEY=..."`), then run:

```bash
cd frontend

# Customer
flutter run --flavor customer \
  --dart-define=APP_CLIENT=customer \
  --dart-define=MAPS_API_KEY="YOUR_IOS_MAPS_SDK_KEY"

# Console
flutter run --flavor console \
  --dart-define=APP_CLIENT=console \
  --dart-define=MAPS_API_KEY="YOUR_IOS_MAPS_SDK_KEY"

# Employees
flutter run --flavor employees \
  --dart-define=APP_CLIENT=employees \
  --dart-define=MAPS_API_KEY="YOUR_IOS_MAPS_SDK_KEY"
```

> Minimum iOS deployment target is **iOS 15.0** (`IPHONEOS_DEPLOYMENT_TARGET = 15.0` in `Runner.xcodeproj/project.pbxproj`), compatible with `google_maps_flutter_ios` 2.18.x / `GoogleMaps` 9.x.

---

## 5. What `"Map unavailable"` Means

When `kMapsApiKey` (`String.fromEnvironment('MAPS_API_KEY')`) is empty at compile time, `AppMap` intentionally renders the localized `"Map unavailable"` card (`Key('app_map_unavailable')`) instead of initializing a blank or crashed native map view.

In this degraded state:
- Address search suggestions, manual address typing, saved places, booking confirmation, courier job state transitions, chat, and order timelines continue to work normally.
- If you see `"Map unavailable"` on a local build unexpectedly, verify `--dart-define=MAPS_API_KEY=...` was passed to `flutter run` / `flutter build`. If the placeholder card disappears and the native map area shows a beige grid without tiles, check that the native placeholder (`MAPS_API_KEY` env/`-PMAPS_API_KEY` on Android, or `MAPS_API_KEY` build setting on iOS) matches your app ID / signing SHA-1 in Google Cloud Console.
