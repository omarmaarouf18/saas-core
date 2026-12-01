# Worklog: MAPS-QA — verify and finish MAPS-SDK, ADDR-GEO and ROAD-DISTANCE

## Task and scope
- Task ID: `MAPS-QA` (runs in parallel with `MAPS-CI`; `MAPS-CI` is already merged into `logic-exploitation` at `ba018a39`)
- Item IDs covered: Items 1–6 (completed)
- Allowed paths (lane from the task prompt):
  - `frontend/lib/**`, `frontend/test/**`, `frontend/integration_test/**`
  - `frontend/docs/MAPS_DEVICE_CHECK.md`, `frontend/docs/MAPS_LOCAL_DEV.md`
  - `services/user-service/internal/geo/**`, `services/user-service/internal/handlers/geo_handlers*.go`, `quote_handlers*.go`, `trip_pricing*.go` (+ tests) — fixes only
  - `tests/contracts/**`, `tests/e2e/**`
  - `docs/api/**`, `docs/APPLICATION_MAP.md` (via `make docs` only)
  - `docs/worklog/MAPS-QA.md`
- Out of lane untouched: `jobs_handlers.go`, `store/**`, `api-gateway`, other services, `shared/**`, `infrastructure/**`, `.github/**`, `Makefile`, `go.mod`/`go.sum`, `frontend/pubspec.*`, `frontend/android/**`, `frontend/ios/**`, `MAPS-CI`'s lane (`frontend/.github/**`, `frontend/fastlane/**`, `frontend/docs/STORE_TESTING.md`, `frontend/docs/CI_CD.md`, `scripts/**`), `AI_CONTEXT.md`, `docs/changelog/**`, `docs/frontend/STATUS.md`.
- Agent branch: `agent/MAPS-QA-maps-verify`, created from `logic-exploitation` (`ba018a39`)

## Environment check
```text
/home/omarmaarouf/Projects/saas-core-wt/MAPS-QA
## agent/MAPS-QA-maps-verify
```

## Item 1 — Baseline Acceptance Audit (merged base `ba018a39`)

| Area | Command / Check | Result | Output summary |
|---|---|---|---|
| MAPS-SDK | `grep -rn "tile\.openstreetmap\.org\|flutter_map" frontend/lib frontend/test` | PASS | `(0 matches)` |
| MAPS-SDK | `xmllint --noout frontend/android/app/src/main/AndroidManifest.xml frontend/ios/Runner/Info.plist` | PASS | `xmllint OK` |
| MAPS-SDK | `cd frontend && flutter build apk --config-only --flavor customer --dart-define=APP_CLIENT=customer` | PASS | exit `0` |
| ADDR-GEO | `cd services/user-service && go test -count=1 ./internal/geo/... ./internal/config/...` | PASS | `internal/geo` `0.406s`, `internal/config` `0.002s` |
| ROAD-DISTANCE | `cd services/user-service && MONGO_URI=... go test -count=1 ./internal/store -run 'TestMongoDB_AcceptJobOffer_PersistsRoadDistanceAndSingleWinner'` | PASS | `internal/store` `0.611s` |
| ADDR-GEO + ROAD-DISTANCE | `cd services/user-service && go test -count=1 ./internal/handlers -run 'TestGeoHandlers\|TestPriceTrip_\|TestBookingRoadDistance_\|TestQuoteJob_'` | PASS | `internal/handlers` `2.455s` |
| ROAD-DISTANCE | `cd tests/contracts && go test -count=1 ./... -run TestContract_FrontendToUser_QuoteJob` | PASS | `tests/contracts` `0.004s` |
| Frontend suite | `cd frontend && flutter analyze && flutter test <maps/geo/quote/distance tests>` | PASS | `0` analyze issues, `78/78` passed |

### Unverified closures from prior worklogs
- **Closed in `MAPS-CI`**: passing `MAPS_API_KEY` and fail-closed guards across `build-apk.yml`, `store-testing.yml`, and `fastlane/Fastfile`.
- **Remains open (external environment / owner)**: see **Unverified** below.

## Item 2 — Findings Review & Fixes

| # | Finding | Status | Fix / Verification summary |
|---|---|---|---|
| 2.1 | Fake vs real marker semantics | **OPEN → FIXED** | `_GoogleMapHost` previously ignored `AppMapMarker.semanticLabel`. Added `buildGoogleMapMarker` (plus `@visibleForTesting resolveAppMarkerAccessibilityLabel`) in `frontend/lib/core/maps/app_map.dart` setting `infoWindow: gmf.InfoWindow(title: ...)` and `consumeTapEvents: marker.onTap != null`, and updated `FakeAppMap` in `frontend/test/helpers/fake_app_map.dart` to derive its `Semantics` and tap handler from `buildGoogleMapMarker`. Added unit and fleet-map TalkBack widget tests. *(Unrelated shared-widget fix per CLAUDE.md.)* |
| 2.2 | Silent marker bitmap failure | **OPEN → FIXED** | `AppMarkerBitmapCache.resolve` in `frontend/lib/core/maps/map_marker_renderer.dart` previously swallowed render errors. Added `debugPrint` logging with error + stack trace, `@visibleForTesting` renderer seam, and bounded retry (`_failures` map, `_maxAttempts = 2`: allows 1 retry, stops after 2 consecutive failures). Added transient-retry and permanent-cap tests in `frontend/test/core/maps/app_map_test.dart`. *(Unrelated shared-widget fix per CLAUDE.md.)* |
| 2.3 | iOS minimum version compatibility | **PASS (no code edit)** | Verified `IPHONEOS_DEPLOYMENT_TARGET = 15.0` across all 12 configurations in `frontend/ios/Runner.xcodeproj/project.pbxproj`, and confirmed `google_maps_flutter_ios 2.18.7` podspec/README support `GoogleMaps` 9.x / `Google-Maps-iOS-Utils` 6.x on iOS 15+. |
| 2.4 | Local developer setup docs | **FIXED** | Added `frontend/docs/MAPS_LOCAL_DEV.md` documenting the `MAPS_API_KEY` vs `GOOGLE_MAPS_SERVER_KEY` split, Android (`--flavor` + `-PMAPS_API_KEY`/`MAPS_API_KEY` + `--dart-define=MAPS_API_KEY`), iOS (`MAPS_API_KEY` build setting + `--dart-define`), backend fallback behavior, and `"Map unavailable"`. |
| 2.5 | Pin text sticks after failed `/geo/reverse` | **AUDITED → REGRESSION-TESTED** | Verified `_reverseAt` in `frontend/lib/features/customer/picker_page.dart` updates `_lastReversedPos` only on success and never overwrites `_address.text` in `catch (_)`. Added regression test in `frontend/test/features/customer/picker_geo_test.dart` proving typed text stays intact and the failed point retries on the next stop. |
| 2.6 | Compact-viewport vertical overflow in picker | **FOUND → FIXED** | The new `320x640` AR+RTL picker QA test with open autocomplete suggestions hit `A RenderFlex overflowed by 7.0 pixels on the bottom` in `frontend/lib/features/customer/picker_page.dart`. Bounded `QdDockedPanel` to `maxHeight: (constraints.maxHeight - 150).clamp(0.0, constraints.maxHeight)` with `Flexible(child: SingleChildScrollView(...))` above the pinned confirm CTA. Confirmed `be_gaps_goldens_test.dart` (`picker_saved` AR/EN/dark) remains pixel-identical and all compact `320x640` RTL checks pass with zero overflow. |

## Item 3 — Automated QA Coverage Added
- **Contracts** (`tests/contracts/user_geo_contract_test.go`, `tests/contracts/user_quote_contract_test.go`):
  - Method, path, JSON tag, and Dart consumer parity checks for `/users/geo/autocomplete`, `/users/geo/place`, `/users/geo/reverse`, and `/users/jobs/quote`, including all documented error codes (`geo_unavailable`, `geo_upstream_error`, `geo_rate_limited`, `geo_place_not_found`, `invalid_query`, `invalid_session`, `invalid_place_id`, `invalid_coordinates`, `rate_limited`).
- **Backend fake-Google E2E handler flows** (`services/user-service/internal/handlers/quote_handlers_test.go` — `TestGeoQuoteBooking_E2E_FakeGoogle`):
  - Autocomplete → Place Details → Quote → Direct Book (`booked == quoted`).
  - Pin move → Reverse Geocode → Quote → Direct Book.
  - Cascade Quote → `TrackJob` pre-acceptance (`booked_distance == 0`, `locked_escrow_amount == 0`) → `AcceptJobOffer` (`distance_km`, `duration_min`, `distance_source == "road"`, `locked_escrow_amount == quoted`).
- **Frontend E2E, RTL, narrow-screen, and live marker tests**:
  - `frontend/test/features/customer/maps_booking_e2e_test.dart`: Flow A (search → tap suggestion → `placeDetails` → confirm → quote → book) and Flow B (pin drag → `reverseGeocode` → confirm → quote → book).
  - `frontend/test/features/customer/picker_geo_test.dart`: failed reverse preservation + retry test; `320x640` Arabic RTL open suggestions overflow check.
  - `frontend/test/features/customer/booking_quote_test.dart`: `320x640` Arabic RTL quote distance/ETA & price card overflow check.
  - `frontend/test/features/courier/active_job_page_test.dart`: live `EmployeeLocationProvider` updates move `courier_map_self`.
  - `frontend/test/features/customer/order/active_view_test.dart`: live `MapTrackingProvider.setCourier` updates move `ord_map_courier_emp-1`.

## Item 4 — Physical Device Checklist & Local Setup Docs
- Created `frontend/docs/MAPS_LOCAL_DEV.md`
- Created `frontend/docs/MAPS_DEVICE_CHECK.md` (covers all 10 scenarios across `app.waddify`, `app.waddify.console`, and `app.waddify.employees` with Expected outcomes and `[ ] PASS / [ ] FAIL` checkboxes).

## Item 5 — Google Maps SKU Cost & Loop Audit

### Audited call paths & runaway-loop checks
| SKU / Endpoint | Trigger | Guardrails verified in code | Max calls per trip / loop check |
|---|---|---|---|
| **Maps SDK Android / iOS** | Opening picker, track, courier, or fleet map (`AppMap`) | Single native map host per screen; markers/polylines update in place via `setState` without recreating controller. | Mobile Maps SDK loads; no polling or widget-rebuild map recreation loop. |
| **Places Autocomplete** (`GET /users/geo/autocomplete`) | User edits `AddressSearchField` | `400 ms` debounce, `3..100` rune bounds (`geoQueryMinRunes`/`geoQueryMaxRunes`), `_onControllerChanged` suppresses search on programmatic text updates, single `_sessionToken` closed on selection, server rate limit `30 req/min` (`user:geo_autocomplete`). Zero cache. | Bundled into Place Details session billing on selection; ~0.2–0.5 unclosed sessions per booking *(estimate)*. |
| **Places Details** (`GET /users/geo/place`) | Tapping a suggestion | Fires once on tap, closes session token, server rate limit `20 req/min` (`user:geo_place`). Zero cache. | 0–2 calls per completed booking *(0 if user uses pin/manual/saved address)*. |
| **Geocoding Reverse** (`GET /users/geo/reverse`) | Picker `onCameraIdle` only (`isIdle == true`) | Never called during `onCameraMove` or programmatic moves (`_programmaticTarget`), skips stops `<= 15 m` from last succeeded `_lastReversedPos`, server rate limit `30 req/min` (`user:geo_reverse`). Zero cache. | ~0–2 calls per completed booking (no retry loop on failure). |
| **Routes API `ComputeRoute` — Quote** (`POST /users/jobs/quote`) | Drop-off / pickup confirmation in `CustomerBookingPage` (`_pick`) | `600 ms` debounce, never called in `build()`, single in-flight + `_quoteSeq` stale-response discard, minimal field mask (`routes.distanceMeters,routes.duration`), `DRIVE` + `TRAFFIC_UNAWARE`, server rate limit `20 req/min` (`user:quote`). Zero cache. | ~1 call per booking draft (plus 1 if user edits stop). |
| **Routes API `ComputeRoute` — Authoritative** (`priceTrip` at direct book or cascade `AcceptJobOffer`) | Job price calculation | Called once per booking pricing lock (`TrackJob` or `AcceptJobOffer`); fallback errors log rate-limited once per minute per reason. Zero cache. | 1 call per completed booking. |

### Estimated call volume per 1,000 completed bookings *(inferred from code paths; assumes ~20% abandoned carts and ~50/50 split between search and pin drag)*
- **Places Autocomplete**: ~500–600 sessions (~150–250 unclosed abandoned sessions; remaining closed via Place Details).
- **Place Details**: ~500–800 calls (`1 per chosen suggestion`).
- **Geocoding Reverse**: ~800–1,200 calls (`0–2 per pin flow`).
- **Routes API (`ComputeRoute`, Essentials SKU — traffic-unaware + `distanceMeters,duration`)**: ~2,000–2,300 calls (~1,000–1,200 quotes + 1,000 booking/acceptance locks).
- **Loop audit result**: Zero retry loops, zero `build()`-triggered API calls, zero `onCameraMove` network calls.

## Changes per commit (message only — NO 40-char SHAs)
1. `fix(maps): expose marker semantics on GoogleMap host and lock fake parity (MAPS-QA)`
2. `fix(maps): debug-log marker bitmap failures and allow one retry (MAPS-QA)`
3. `test(contracts,handlers): add geo/quote contract tests and fake-Google booking E2E flows (MAPS-QA)`
4. `test(maps-qa): add frontend maps/geo E2E tests and fix compact picker overflow (MAPS-QA)`
5. `docs(frontend): add Maps local dev setup and device verification checklist (MAPS-QA)`
6. `docs(maps-qa): complete MAPS-QA verification worklog and cost check (MAPS-QA)`

## Verification
- Final `make check` ran cleanly before Commit 6 with zero failures across Go, contracts, security scans, docs/script checks, and the full Flutter test & golden suite.
- Targeted final checks re-run after Commit 6 (`go test` in `services/user-service` & `tests/contracts`, `flutter test` on the QA/maps/geo/quote/distance specs, and `git diff --name-only logic-exploitation..HEAD`).

## Unverified
- **Physical Android/iOS device Google Maps rendering, TalkBack focus/announcements, and Play/App Store API key signature restrictions**: cannot run on headless Linux CI/workstation; covered by owner execution of `frontend/docs/MAPS_DEVICE_CHECK.md`.
- **Live Google Cloud APIs (Places New, Geocoding, Routes `ComputeRoute`) with a funded GCP key**: not called from CI (no live key present); covered against `httptest` fakes + fail-open fallback verification.
- **macOS Xcode archive / CocoaPods native `GoogleMaps` iOS build**: not built on this Linux host (covered by `frontend/.github/workflows/store-testing.yml` on `macos-15`).
- **Full Docker multi-service staging E2E (`tests/e2e/cuj_a_test.go`)**: not executed against Docker Compose in this task; covered at handler-store level in `TestGeoQuoteBooking_E2E_FakeGoogle`.
