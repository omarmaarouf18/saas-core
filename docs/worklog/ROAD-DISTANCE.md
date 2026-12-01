# Worklog: ROAD-DISTANCE — price on the real road distance (A → B), with a server quote

## Task and scope
- Task ID: `ROAD-DISTANCE` (Issue #49, 4 of 4; parallel to `MAPS-QA` and `MAPS-CI`)
- Item IDs covered: Items 1–6 (complete)
- Allowed paths (lane from the task prompt + explicit owner approvals):
  - `services/user-service/internal/geo/routes*.go` (+ tests)
  - `services/user-service/internal/geo/client.go`: only `RoutesTimeout` / `routesTimeout`
  - `services/user-service/internal/models/**`: only the new `Job` fields (`distance_km`, `duration_min`, `distance_source`) and quote request/response types (`QuoteJobRequest`, `QuoteJobResponse`)
  - `services/user-service/internal/handlers/trip_pricing.go` (+ test), minimal pricing hooks in `services/user-service/internal/handlers/jobs_handlers.go`, quote handler/route (`quote_handlers.go`, `quote_handlers_test.go`, `handlers.go`), and approved distance/price updates in `cascade_dispatch_repro_test.go`, `employee_dispatch_pricing_test.go`, `trip_distance_pricing_repro_test.go`
  - `services/user-service/internal/store/mongodb.go` (`AcceptJobOffer` `$set` only) + `mongodb_test.go` (approved out-of-lane edit)
  - `tests/contracts/user_quote_contract_test.go`
  - `docs/adr/0006-negotiable-transport-pricing.md` (implementation note at the end only), `docs/api/QUOTE_API.md`, `docs/APPLICATION_MAP.md` (via `make docs`), `docs/worklog/ROAD-DISTANCE.md`
  - `frontend/lib/core/pricing/trip_quote.dart`, `frontend/lib/features/customer/price_estimate.dart`, `frontend/lib/features/customer/booking_page.dart`, `frontend/lib/features/courier/offer_page.dart`, `frontend/lib/features/courier/active_job_page.dart`, `frontend/lib/features/customer/order/order_sections.dart`, `frontend/lib/models/job.dart` (approved out-of-lane minimal edit), `frontend/lib/providers/employee_jobs_provider.dart` (approved out-of-lane minimal edit), `frontend/lib/l10n/app_*.arb` (+ regenerated `app_localizations*.dart`), matching `frontend/test/**`
  - Parallel exclusions untouched: `MAPS-CI` (`frontend/.github/**`, `frontend/fastlane/**`, `frontend/docs/**`), `MAPS-QA` (`frontend/lib/core/maps/**`, `frontend/lib/core/geo/**`, `frontend/lib/features/customer/picker_page.dart`, `frontend/lib/features/account/**`, `geo_handlers*.go`)
- Agent branch: `agent/ROAD-DISTANCE-road-distance-pricing`, created from `logic-exploitation` (`d3440259`)

## Environment check
Verified via `run_workflow` with `Cwd: /home/omarmaarouf/Projects/saas-core-wt/ROAD-DISTANCE` (`run_command` fails at spawn because its default working directory still points at the removed `~/CS tools/Antigravity/SaaS prototype` path):
```text
/home/omarmaarouf/Projects/saas-core-wt/ROAD-DISTANCE
## agent/ROAD-DISTANCE-road-distance-pricing
?? docs/worklog/ROAD-DISTANCE.md
?? services/user-service/internal/geo/routes.go
```

## Owner decisions — confirmed (2026-12-01)
1. Pricing distance = Google Routes API driving distance from pickup (A) to drop-off (B). Never from live GPS (ADR-0002).
2. Traffic-unaware routes (`DRIVE`, `TRAFFIC_UNAWARE`).
3. Fallback when Routes fails, times out (2 s) or the key is missing: `straight-line × 1.3`, `distance_source = "estimate"`. Booking and quote are never blocked because of Routes.
4. All categories (`delivery`, `shipping`, `transport`), including the transport `P_system` baseline and its ±50% bounds.
5. Distance computed and locked at the existing pricing point (booking in `TrackJob` for direct assignment; acceptance in `AcceptJobOffer` for cascade dispatch). Cascade `TrackJob` keeps `BookedDistance == 0` and `LockedEscrowAmount == 0` before acceptance. Existing jobs keep their stored price.
6. Store `distance_km`, `duration_min`, `distance_source` (`road` | `estimate`) on the job; courier and customer screens show `"12.4 km · 25 min"` with `"approx."` / `"تقريباً"` for estimates and hide the row on legacy/unpriced jobs. (Owner confirms storage with counsel separately; implemented.)
7. Pre-booking price: Option A — a server quote endpoint (`POST /users/jobs/quote`). The customer sees the price computed by the same `priceTrip` function that prices the booking (for cascade bookings, the quote uses `priceTrip` with the service's tariff and is recomputed at acceptance with the same function). Direct bookings recompute at booking (two Routes calls per completed booking; accepted).
8. Google terms (binding): Routes results are never cached on server, Redis, or client.
9. Owner out-of-lane approvals (2026-12-01):
   - Approved updating expected distance/price values ONLY (never changing when pricing happens) in `cascade_dispatch_repro_test.go`, `employee_dispatch_pricing_test.go`, and `trip_distance_pricing_repro_test.go`, injecting a fake Routes client for known road distance + asserting the `× 1.3` fallback when the key is missing.
   - Approved editing `AcceptJobOffer` in `services/user-service/internal/store/mongodb.go` (lines 1149–1169) ONLY to add `distance_km`, `duration_min`, `distance_source` to the existing `$set` next to `booked_distance` (CAS filter, status transition, escrow fields, and errors unchanged), plus `TestMongoDB_AcceptJobOffer_PersistsRoadDistanceAndSingleWinner` in `mongodb_test.go`.
   - Approved editing `frontend/lib/models/job.dart` and `frontend/lib/providers/employee_jobs_provider.dart` ONLY to add and preserve optional `distance_km`, `duration_min`, and `distance_source` fields (legacy jobs without them still parse).

## Decisions & architectural notes
- **Minimal out-of-lane callouts**:
  - `services/user-service/internal/geo/client.go`: added `RoutesTimeout time.Duration` (`Config`) and `routesTimeout time.Duration` (`Client`, default 2 s); Places/Geocoding code untouched.
  - `services/user-service/internal/store/mongodb.go`: lines 1149–1169 updated `AcceptJobOffer` signature and `$set` map (`distance_km`, `duration_min`, `distance_source` when `distanceSource != ""`); CAS filter, status/escrow fields, and ADR-0009 single-winner behavior unchanged.
  - `frontend/lib/models/job.dart` & `frontend/lib/providers/employee_jobs_provider.dart`: optional nullable `distanceKm`, `durationMin`, `distanceSource` fields parsed in `Job.fromJson` and preserved across all 5 local `Job(...)` copies in `EmployeeJobsProvider`.
- **Quote rate limit justification (ADR-0016)**:
  - `POST /users/jobs/quote` uses per-user fixed-window rate limit `user:quote` = **20 requests / minute** (implemented via `u.rateLimiter.Allow(ctx, "user:quote", claims.UserID, 20, time.Minute)` in `quote_handlers.go`).
  - With a 600 ms client debounce + single in-flight request queue, interactive drop-off drags/edits generate at most 2–4 quotes per booking attempt, leaving generous headroom for retries while bounding accidental loops or quota abuse to at most 20 Routes calls/user/minute.
- **Worked example (Cairo A → B)**:
  - Sample route: pickup `(30.0444, 31.2357)` (Tahrir) to drop-off `(30.0600, 31.2200)` (Zamalek), straight-line Haversine distance ≈ **2.3 km** (`2.30 km`).
  - Typical urban Cairo driving route across bridge/streets: **3.2 km · 9 min** (`distance_source = "road"`).
  - With sample tariff `Base = EGP 20`, `PricePerKM = EGP 5/km`:
    - **Old straight-line price**: `20 + 2.30 × 5 = EGP 31.50`.
    - **New road-distance price**: `20 + 3.20 × 5 = EGP 36.00` (computed identically by `priceTrip` in `POST /users/jobs/quote` and `TrackJob` / `AcceptJobOffer`; `quote.price == booked price`).
    - **When Routes fails / key missing (`1.3×` fallback)**: `roundDistanceKM(2.30 × 1.3) = 2.99 km` (`roundDistanceKM` rounds to 3 decimals), `distance_source = "estimate"`, price `20 + 2.99 × 5 = EGP 34.95`.
    - **Old app version gap**: Un-updated mobile clients still preview `EGP 31.50` client-side via `estimateTripPrice` (`distance × rate`) while the updated backend charges `EGP 36.00` (+14.3% gap, larger on bridge/ring-road detours — e.g. 8 km straight-line vs 12.4 km road at EGP 5/km is EGP 60 vs EGP 82).
- **Cost & quota note**:
  - Each completed booking performs **2 Google Routes API calls** (`ComputeRoute`): one on `POST /users/jobs/quote` (after 600 ms drop-off debounce) and one authoritative recompute on `TrackJob` (direct) or `AcceptJobOffer` (cascade). Abandoned quotes add 1 call each; at-rest `DRIVE` + `TRAFFIC_UNAWARE` with `routes.distanceMeters,routes.duration` falls in Routes Essentials (~10,000 free calls/month per Google billing tier), with zero server or client caching per Google terms.
- **Deploy note**:
  - **Deploy backend (`user-service`) first**: until `GOOGLE_MAPS_SERVER_KEY` (with Routes API enabled) is configured on the server, `geo.ErrUnavailable` / upstream errors automatically trigger the `straight-line × 1.3` fallback (`distance_source = "estimate"`) and rate-limited server logs (at most 1/min per reason class: `unavailable` / `timeout` / `rate-limited` / `upstream`), so neither `/users/jobs/quote` nor booking/acceptance breaks during rollout.
  - Older frontend builds without `POST /users/jobs/quote` remain compatible with the updated backend: `TrackJob` / `AcceptJobOffer` ignore client estimates and compute & lock the authoritative road price on the server (while ignoring the optional `distance_km`/`duration_min`/`distance_source` fields cleanly on older clients, and newer clients hide those labels on legacy jobs where fields are null).
  - **Cascade dispatch note**: `POST /users/jobs/quote` quotes cascade services using the same `priceTrip` function and service tariff, while `TrackJob` still inserts cascade jobs with `BookedDistance == 0` / `LockedEscrowAmount == 0` and `AcceptJobOffer` recomputes & locks distance/price on acceptance.

## Changes per commit (message only — NO 40-char SHAs)
1. `feat(geo): finish Routes API ComputeRoute client with timeout and tests (ROAD-DISTANCE)` — `services/user-service/internal/geo/client.go`, `services/user-service/internal/geo/routes.go`, `services/user-service/internal/geo/routes_test.go`
2. `feat(user-service): price trips via Google Routes with 1.3x estimate fallback (ROAD-DISTANCE)` — `services/user-service/internal/models/models.go`, `services/user-service/internal/store/mongodb.go`, `services/user-service/internal/store/mongodb_test.go`, `services/user-service/internal/handlers/trip_pricing.go`, `services/user-service/internal/handlers/trip_pricing_test.go`, `services/user-service/internal/handlers/jobs_handlers.go`, `services/user-service/internal/handlers/cascade_dispatch_repro_test.go`, `services/user-service/internal/handlers/employee_dispatch_pricing_test.go`, `services/user-service/internal/handlers/trip_distance_pricing_repro_test.go`
3. `feat(user-service): add POST /users/jobs/quote endpoint, contract test, and API docs (ROAD-DISTANCE)` — `services/user-service/internal/models/models.go`, `services/user-service/internal/handlers/handlers.go`, `services/user-service/internal/handlers/quote_handlers.go`, `services/user-service/internal/handlers/quote_handlers_test.go`, `tests/contracts/user_quote_contract_test.go`, `docs/api/QUOTE_API.md`, `docs/APPLICATION_MAP.md`
4. `feat(frontend): show debounced server trip quote and ETA on booking screen (ROAD-DISTANCE)` — `frontend/lib/core/pricing/trip_quote.dart`, `frontend/lib/features/customer/price_estimate.dart`, `frontend/lib/features/customer/booking_page.dart`, `frontend/lib/l10n/app_en.arb`, `frontend/lib/l10n/app_ar.arb`, `frontend/lib/l10n/app_localizations*.dart`, `frontend/test/features/customer/booking_page_test.dart`, `frontend/test/features/customer/booking_quote_test.dart`
5. `feat(frontend): display road distance and ETA on courier and customer job views (ROAD-DISTANCE)` — `frontend/lib/models/job.dart`, `frontend/lib/providers/employee_jobs_provider.dart`, `frontend/lib/core/pricing/trip_quote.dart`, `frontend/lib/features/courier/offer_page.dart`, `frontend/lib/features/courier/active_job_page.dart`, `frontend/lib/features/customer/order/order_sections.dart`, `frontend/test/features/courier/courier_distance_eta_test.dart`, `frontend/test/features/customer/order/order_distance_eta_test.dart`
6. `docs(road-distance): add ADR-0006 note and complete ROAD-DISTANCE worklog (ROAD-DISTANCE)` — `docs/adr/0006-negotiable-transport-pricing.md`, `docs/worklog/ROAD-DISTANCE.md`
7. `fix(user-service): rate-limit Routes fallback logging and fix worklog review notes (ROAD-DISTANCE)` — `services/user-service/internal/handlers/trip_pricing.go`, `services/user-service/internal/handlers/trip_pricing_test.go`, `docs/worklog/ROAD-DISTANCE.md`

## Verification
- Backend geo (`./internal/geo/...`): `9/9` tests PASS (fake `httptest` Routes server, headers/body, no-cache double call, missing key, timeout, upstream errors, invalid coords).
- Backend store (`TestMongoDB_AcceptJobOffer_PersistsRoadDistanceAndSingleWinner`): PASS against local MongoDB; proves `distance_km`, `duration_min`, `distance_source` persistence on winning accept and single-winner CAS.
- Backend handlers (`./internal/handlers` including `TestPriceTrip_RoadAndFallback`, `TestPriceTrip_FallbackLogging`, `TestBookingRoadDistance_LockedPriceTransportBoundsAndLegacyRead`, `TestQuoteJob_*`, plus updated pricing/cascade/employee dispatch tests): PASS.
- Contract test (`TestContract_FrontendToUser_QuoteJob`): PASS (AST + HTTP round-trip verification between Dart request/response keys and Go `QuoteJobRequest`/`QuoteJobResponse`).
- Frontend (`flutter analyze` + full `flutter test`, including `booking_quote_test.dart`, `booking_page_test.dart`, `booking_v2_test.dart`, `arb_label_guard_test.dart`, `courier_distance_eta_test.dart`, `order_distance_eta_test.dart`, and existing courier/order goldens): PASS (`1510` tests pass).
- Full `make check` gate (Go format/vet/gosec/govulncheck/test, contracts, `docgen`, `gitleaks`, scripts, `flutter analyze`, `flutter test`): PASS.

## Unverified
- **Live Google Routes API network calls**: blocked from sandboxed CI/worktree; verified against `httptest` fake servers in `routes_test.go`, `trip_pricing_test.go`, and `quote_handlers_test.go`, plus fallback behavior when the API key is absent.
- **Full multi-service Docker E2E (`tests/e2e/cuj_a_test.go`) & real device APK smoke**: not run in this task; covered at unit/handler/contract/widget levels.

## Follow-ups
- `docs/APPLICATION_MAP.md`: the regenerated row for `POST /users/jobs/quote` contains `<!-- TODO: verify manually -->` under `Targets` because `shared/infra/docgen/generator.go` only parses direct `ParseToken` calls in handlers (out-of-lane to modify `shared/**`; identical to `/users/geo/*`).
- Owner to confirm storage of `distance_km`, `duration_min`, and `distance_source` with counsel as noted in Decision 6.
