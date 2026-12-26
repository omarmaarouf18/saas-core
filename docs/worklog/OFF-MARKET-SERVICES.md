# Worklog: OFF-MARKET-SERVICES — suspended owners and hidden service details

## Task and scope
- Task ID: OFF-MARKET-SERVICES
- The two findings of HIDDEN-SERVICE-BOOKING, on top of that branch.
- Branch: `claude/suspended-owner-services`

## What was wrong
- The services of a suspended owner stayed in the marketplace and could be
  booked. No courier was assigned, so the order was `unavailable` at once.
- `GET /users/services/{id}` returned a hidden service, with `hidden_reason` and
  `hidden_by`, to anyone. `GET /users/services?id=` did the same for a caller who
  sent the owner's plain ID, and every listed service shows that ID.

## What changed
- `TrackJob` reads the owner's standing in the call to auth-service that it
  already made for the KYC status, and answers `404 service_not_offered` for a
  suspended owner. So a suspension stops bookings at once.
- The marketplace list, the single service lookup and the quote leave out the
  services of suspended owners. They remember an owner's standing for one minute
  per replica, so the list can lag a suspension or a reactivation by a minute.
- Both single service lookups share one handler. An off-market service is 404
  except with the signed token of its owner or the internal token.
- No app change: the app already has the text for `service_not_offered`.

## Decisions taken
- Ask auth-service instead of copying a flag onto the services: owners who are
  already suspended are covered with no migration, and nothing can drift.
- When auth-service is down the list shows the services as they are, after at
  most two seconds. Booking answers 503 then, as before.
- Orders booked before the suspension are not touched.

## Verification
- `off_market_service_test.go` failed on the old code for the list, the booking,
  the quote and the lookups, and passes now.

## Unverified
- Not run against staging or on a phone.

## Follow-ups / out-of-lane findings
- `GET /users/services/{id}/photo` still serves the photo of an off-market
  service to any signed-in user. A reviewer can remove a bad photo on its own.

## Open questions
- none
