# Worklog: HIDDEN-SERVICE-BOOKING — a hidden service takes no new booking

## Task and scope
- Task ID: HIDDEN-SERVICE-BOOKING
- Found while documenting the services moderation; the owner asked to stop it
  completely. Orders booked before the hiding carry on.
- Branch: `claude/hidden-service-booking`, from `logic-exploitation`

## What was wrong
- Hiding a service only removed it from the marketplace list. Anyone who still
  had its ID (an open page, "Order again") could book it and get a quote.

## What changed
- `TrackJob` (service lookup and owner-token paths, with or without a chosen
  courier) and `QuoteJob` answer `404 service_not_offered` for a hidden service.
  These are the only paths that start a booking: the code has no scheduled or
  repeating bookings, and "Order again" in the app goes through `TrackJob`.
- The answer never carries the hiding reason. That is for the owner.
- The check runs after the idempotency replay, so an app that resends a booking
  made before the hiding still gets its order back.
- App: a message in both languages on the booking page, already at the price
  quote, and on "Order again". Installed apps show the server's English
  sentence on the booking page and "This item isn't available." on "Order again".

## Decisions taken
- 404 like the public lookup of a hidden service.
- "Order again" now uses the booking error texts, so its other known booking
  errors are localized too.

## Verification
- `hidden_service_booking_test.go` failed on every booking path and on the quote
  before the change, and passes after it.
- Flutter tests for the quote banner, "Order again" and both languages.

## Unverified
- Not run on a phone.

## Follow-ups / out-of-lane findings
- **Suspended owner**: the services stay in the marketplace and can be booked.
  No courier is assigned (`verifyEmployeeAssignment` refuses them), so the
  customer gets an order that is `unavailable` at once ("all couriers are
  currently busy") instead of being told that the business is not available.
  Shown by a temporary test, not committed.
- `GET /users/services/{id}` returns a hidden service to anyone, with
  `hidden_reason` and `hidden_by`. `GET /users/services?id=` does hide it.

## Open questions
- none
