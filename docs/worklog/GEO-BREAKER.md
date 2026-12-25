# Worklog: GEO-BREAKER — address lookup failures must not stop booking

## Task and scope
- Task ID: GEO-BREAKER. Found while trying the customer app against the
  staging stack without a Google key.
- Paths: `services/api-gateway/internal/config/`, `services/api-gateway/cmd/`

## Problem
- The geo endpoints answer 503 without `GOOGLE_MAPS_SERVER_KEY` (and when
  Google is down). The gateway counts every upstream 5xx, retries included,
  against one breaker for all of `/api/v1/users/`.
- Picking a place on the map and typing an address was enough to open it.
  Quote and booking then answered 502: "We couldn't place your order".

## Decisions taken
- `/api/v1/users/geo/` is its own gateway route, so it has its own breaker.
  The 503 `geo_unavailable` contract is unchanged. While the geo breaker is
  open the app gets 502 for lookups and falls back to typing, as before.

## Verification
- `TestGeoFailuresDoNotBlockBooking` fails without the new route (502) and
  passes with it.
- Customer app journey against the staging stack: see the pull request.
