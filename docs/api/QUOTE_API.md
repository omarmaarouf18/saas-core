# Trip Quote API (`user-service`)

This document specifies the pre-booking trip quote endpoint exposed by `user-service` (proxied externally through `api-gateway` at `/api/v1/users/jobs/quote`, see [ADR-0032](../adr/0032-google-maps-platform.md) and [ADR-0006](../adr/0006-negotiable-transport-pricing.md)).

## Overview & Google Terms

- **Endpoint**: `POST /users/jobs/quote`
- **Purpose**: Computes the exact pre-booking fare, driving road distance (`distance_km`), driving duration (`duration_min`), and distance source (`road` or `estimate`) using the same `priceTrip` function used by `TrackJob` (for direct bookings) and `AcceptJobOffer` (for cascade dispatch bookings).
- **No persistence & no caching**: Quotes do not write to MongoDB and never cache Google Routes API results in memory, Redis, or on the client (per Google Maps Platform Terms of Service).
- **Fallback**: When Google Routes API fails or times out (2 s), `priceTrip` falls back to `straight-line Haversine distance × 1.3` with `distance_source: "estimate"`. When `GOOGLE_MAPS_SERVER_KEY` is unset, it prices the plain straight-line distance (the pre-road-distance fare), also with `distance_source: "estimate"`. Quotes are never blocked by Routes API failures.
- **Cascade bookings**: For cascade-dispatched jobs (`employee_id` omitted at `TrackJob`), the quote computes the fare from the service tariff (`tenant_base_price + distance_km × tenant_price_per_km`), and `AcceptJobOffer` recomputes with `priceTrip` at courier acceptance.

## Authentication & Rate Limiting (ADR-0016)

- **Authentication**: Required (`Authorization: Bearer <jwt>` with role `user` or `customer`, or legacy body `user_token` / `user_id`).
- **Rate limit**: **20 req/min** per authenticated user (`user:quote`), matching ADR-0016's interactive action tier (`trackLimiter`, `proposePriceLimiter`, `respondPriceLimiter`, `geoPlaceLimiter`). Combined with the client's ~600 ms debounce and single in-flight request guard, normal booking flows fire 1–5 quotes while preventing Routes quota abuse. Exceeding the limit returns HTTP `429 Too Many Requests` with `"code": "rate_limited"`.

## Request

```json
{
  "service_id": "svc-123",
  "location": {
    "latitude": 30.0444,
    "longitude": 31.2357
  },
  "destination": {
    "latitude": 30.0600,
    "longitude": 31.2200
  }
}
```

## Responses

### `200 OK` (Delivery / Shipping)

```json
{
  "price": 87.0,
  "distance_km": 12.4,
  "duration_min": 25,
  "distance_source": "road"
}
```

### `200 OK` (Transport — includes `P_system` and ±50% bounds)

```json
{
  "price": 87.0,
  "distance_km": 12.4,
  "duration_min": 25,
  "distance_source": "road",
  "suggested_price": 87.0,
  "min_price": 43.5,
  "max_price": 130.5
}
```

## Error Codes

| HTTP Status | `error` / `code` | Meaning |
| :--- | :--- | :--- |
| `400` | `invalid_json` | Malformed JSON body |
| `400` | `service_id is required` / `service not found` | Missing or unknown `service_id` |
| `400` | `invalid_coordinates` | Missing destination or coordinates outside `[-90, 90]` / `[-180, 180]` |
| `401` | `unauthorized` / `invalid_token` | Missing, invalid, expired, or non-customer JWT |
| `402` | `service_unavailable` | Closed tenant (ADR-0024), identical to `POST /users/jobs/track` |
| `404` | `service_not_offered` | Service hidden by a reviewer, or its owner is suspended; identical to `POST /users/jobs/track` |
| `405` | `method not allowed` | Non-POST method |
| `429` | `rate_limited` | Per-user 20 req/min quote limit exceeded |
