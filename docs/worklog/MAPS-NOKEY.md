# MAPS-NOKEY: release road-distance pricing without a Google key

Branch `agent/MAPS-NOKEY-price-without-maps-key`, from `logic-exploitation` @ 58e7a84e.

## Why

`logic-exploitation` carries ROAD-DISTANCE and ADDR-GEO, which read `GOOGLE_MAPS_SERVER_KEY` in
user-service. The production compose did not pass the key, and the owner does not have one yet.
Without a key, `priceTrip` priced every trip at straight-line distance x 1.3, about 30% above the
fares production charges today. Releasing would have raised every fare.

## What changed

- `priceTrip` (`services/user-service/internal/handlers/trip_pricing.go`): with no key (nil client
  or empty key) it prices the plain straight-line distance with the pre-ROAD-DISTANCE formula
  (`round2(base + haversine x per_km)`, distance unrounded), so fares match today's to the cent.
  The 1.3x factor now applies only when a key is configured and Routes fails or times out. The
  no-key case logs `reason=unavailable` at most once a minute, with its own message.
- Tests: `TestPriceTrip_RoadAndFallback` gains a no-key case that compares with the legacy
  formula; the 1.3x case keeps the upstream-500 and timeout clients. The quote and repro tests
  expect the straight-line price without a key.
- `GOOGLE_MAPS_SERVER_KEY: ${GOOGLE_MAPS_SERVER_KEY:-}` on user-service in the production, local
  and staging compose files, empty by default, so setting it in the VM `.env` later is enough.
  No deploy check: an empty key is valid.
- `.env.example`, `.env.staging.example`, `docs/DEPLOYMENT.md`: the optional key and its effect.
- ADR-0006 note and `docs/api/QUOTE_API.md`: the no-key rule.

## Address search without a key

Unchanged on purpose: the geo endpoints answer 503 `geo_unavailable`, and the app's
`AddressSearchField` already treats that as "unavailable" and falls back to manual typing without
blocking the form (`frontend/lib/core/geo/geo_service.dart`, `address_search_field.dart`).

## Not verified

- The app booking screen against a server without the key (no device run).
- The production deploy.
