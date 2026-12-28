# Worklog: CODE-AUDIT-1 — a database outage is not "missing", unused code removed

## Task and scope
- Task ID: CODE-AUDIT-1
- Item IDs covered: points 1 and 6 of the code audit of 2026-12-26
- Agent branch: claude/project-thread-g80xzu, created from logic-exploitation

## Decisions taken
- `GetByID`, `GetSubscription`, `ListServices`, `ListServicesOpenOnly` and `GetLedger` return an error when the
  database does not answer. Not found stays `nil` with no error.
- Handlers answer 503 `service_unavailable` for it. The paid-tier check keeps its existing 500.
- `reopenClosedAccount` used to let staff of a closed business in when the owner could not be read. It answers 503 now.
- The app ends the session only when `/auth/refresh` answers 400, 401 or 403. Other answers and network errors keep it.
- Not changed: `GetJob`, `GetServiceByID`, `GetWallet`, `GetByEmail` and `GetByUsername` still read an outage as missing.
- Helpers used only by tests stay (`CountJobsByOwner`, `BroadcastGlobal`, `middleware.RateLimit`, `bookJob`, `completeJob`).

## Verification
- The new tests failed before the fix: refresh 401, profile 404, team list 403, paid check 402, own subscription "free",
  market and ledger empty with 200.
- `go test ./...` in api-gateway, auth, notification and user services: pass, against MongoDB 7.0.50.
- `flutter analyze`: no issues. `flutter test`: 1682 pass.

## Unverified
- Not run against a deployed stack or on a device.

## Performance
Measured on one machine with a local MongoDB 7.0.50 and local test servers, so the network cost of production is not in it.
- Marketplace list: the subscriptions of a page are read with one query instead of one per company.
  `BenchmarkListServicesOpenOnly`: 8.6 ms to 1.4 ms for 50 companies, 33.2 ms to 4.0 ms for 200.
- Marketplace list, first load in a minute: owner standing is asked of auth-service 4 at a time instead of one by one.
  50 owners at 20 ms each: 1.03 s to 0.30 s. The first lookup goes alone, so an outage still costs one lookup.
- Gateway: 64 idle connections per service instead of net/http's 2. 200 requests in bursts of 20 opened 182 TLS
  connections before, 20 after.
- App: company photos and chat images are decoded near the size they are drawn at. In the test a 600 px photo in a 40 px
  tile was decoded at 600 × 600 before and 160 × 160 after (screen density 2).
- Not changed: `shared/infra/tlsutil.NewClient` has the same 2 connection default for calls between services
  (`shared/infra` is a hot path).
