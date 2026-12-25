# Worklog: ROUTE-LINE — Road route on the map, and Google functions on the free key

## Task and scope
- Task ID: ROUTE-LINE
- Item IDs covered: none
- Allowed paths: `services/user-service/**`, `frontend/lib/**`, `frontend/test/**`, `docs/api/GEO_API.md`, this file. No hot path is touched.
- Branch: `claude/route-line`, created from `logic-exploitation`

## Decisions taken
- The route comes from the Routes call that already prices the job, so drawing it costs no extra request.
- The points are kept in their own collection (`job_routes`) and deleted after 7 days, or with the customer's account. Google allows coordinates to be kept for at most 30 days.
- Only the job's customer and its courier get the points, only on `GET /users/jobs/get`, and only while the job runs. No endpoint was added.
- The remaining distance is worked out on the phone from the location updates it already gets. Google is never asked per update.
- Before the pickup, the remaining distance is the straight line to the pickup, marked "~". The road for that leg would need one more Routes call per job.
- Pin to address uses Geocoding v4, because the free demo key does not support v3. The price is the same.
- Search retries once with the Arabic letters when the text looks like Arabic typed on an English keyboard: two autocomplete calls at most.
- Without a key, or when Google fails, the straight line and the estimate work as before.

## Changes per commit (message only — NO SHAs)
1. `feat(maps): keep the road route of a job for the apps to draw`
2. `feat(maps): pin to address with Geocoding v4, search in any keyboard layout`
3. `feat(maps): draw the road route and count down the remaining distance`
4. `docs(maps): worklog for the route line`

## Verification
- `make check` — PASS before each commit (server scope for 1 and 2, frontend analyze and tests for 3).
- Job route from booking to the map, with and without a key, against a real local MongoDB: PASS.
- Polyline decoder fuzzed for 10 seconds: PASS.
- Seven active-order goldens changed; checked by eye, the only difference is the remaining-distance line.

## Unverified
- Nothing here has run against real Google data: tests use recorded shapes from Google's documentation. The empty answer of Geocoding v4 is not documented, so both `{}` and an empty list are handled.
- Whether Google itself suggests something useless for mistyped Arabic, which would stop the retry, needs a real key to see.
- Not run on a phone.

## Follow-ups / out-of-lane findings
- With `GOOGLE_MAPS_SERVER_KEY` set, fares use the road distance, so prices go up compared with the straight-line estimate.
- Google's terms forbid showing its search, address and route results on a map that is not Google's (ADR-0032 says the same). Trial builds that show another map need Google's map before they are shared.

## Open questions
- none
