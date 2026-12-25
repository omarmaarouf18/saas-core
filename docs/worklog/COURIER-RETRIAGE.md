# Worklog: COURIER-RETRIAGE — courier findings against redesign A

## Task and scope
- Task ID: COURIER-RETRIAGE. Items: GitHub issues #34 and #36.
- Paths: `services/user-service/internal/**` (server part); `frontend/lib/features/courier/**`,
  `frontend/lib/providers/**`, the job model, l10n and price lines on the customer and owner pages (app part).
- Branch: `claude/courier-price-contact`, from `logic-exploitation` @ 38650a2d. No hot path.

## Issue #34: each finding against the current code
| # | State | Evidence |
|---|---|---|
| F1 blind accept | **Open, worse than written.** The offer page shows a price row, but the server sent no fare or trip distance on any offer, so it read "Not set yet". Order number and recipient name are not on the page. | `TrackJob` cascade path; `offer_page.dart` |
| F2 COD amount | **Open.** The page now uses the agreed, else suggested price, but only transport jobs have those. Delivery and shipping never showed an amount to collect, and "cash today" counted them as 0. | `priceOf`, `todayStats` |
| F3 price attribution | Fixed by redesign A | `negotiation_panel.dart` |
| F4 approved cancellation | Fixed: notification `cancellation_resolved`, and the job moves to My jobs as cancelled with its reason | `notifyEmployeeCancellationResolved`, `jobs_page.dart` |
| F5 cancellation detail | Partly open: the reason sent is not shown back. Withdraw has no server route, so it is not frontend-only. | `active_job_page.dart` |
| F6 own location | Fixed: own marker on the map and the sharing chip | `active_job_page.dart` |
| F7 offer race context | Obsolete: offers go to one courier at a time, and the server hides the other ids on purpose | `NewEmployeeJobResponse` |
| F8 history actions | Open: rows have no tap, chat or rating. The server already accepts courier-to-customer ratings. | `_FinishedRow`, `RateJob` |
| F9 history detail | Partly open: date, drop-off and price are there; pickup is not | `_FinishedRow` |
| B1 addresses | Fixed (job model v2, ADDR-REQUIRED) | `CourierStops` |
| B2 customer contact | **Open for "I am the recipient" bookings**: no name, no phone. ADR-0028 §4.1 already decided the fallback; it was never built. | `v2RecipientForEmployee` |
| B3 earnings, ratings | Open: a courier's own rating is readable from `GET /users/ratings` but shown nowhere. Net pay per job does not exist and needs an owner decision. | `ratings_handlers.go` |
| B4 distance, ETA | Fixed after acceptance (ROAD-DISTANCE); missing on the offer until this task | `TripDistanceEtaRow` |
| B5 cancellation metadata | Covered by `status_history` (role, time, reason) | `RespondCancellation` |
| B6 dispatch context | Obsolete, same reason as F7 | |
| B7 roster workload | Fixed: on-job / free / frozen state, current order, fleet map | `team_page.dart` |

## Issue #36
- Toggle 503: handled and tested (`toggleFailureOf`, `team_pages_test.dart`).
- Staff list 500: handled and tested (error state with retry, never "no couriers").
- Same-second login: **bug, not limited to that case.** When the server rejects a stored session,
  `forceLogout` clears the error, then `fetchUserProfile` sets it again from the same 401, and the sign-in
  page opens with "Incorrect login details." Reproduced with a throwaway test on the unchanged app:
  `authed=false error=Incorrect login details. code=401`. Fix goes with the app part.

## Changes (server)
- New `trip_price` on jobs, for every category, in the owner, customer and courier responses. Set at booking
  when the job is offered to a courier, set again at acceptance. `distance_km`, `duration_min` and
  `distance_source` are on the offer too.
- The courier's job carries the customer's name and phone when the booking has no recipient, only for the
  assigned courier and only while the job is active.

## Changes (app)
- Branch `claude/courier-app`. The price shown is the agreed, else suggested, else trip fare (`Job.price`), on the
  courier, customer and owner pages and in "cash today" (F1, F2).
- Offer page: order number, recipient name, and the customer's own price when there is one (F1).
- "Delivered, collected X" sends X as `actual_cash_amount`. With no known price nothing is sent, as before (F2).
- Cancellation banners show the reason the courier gave (F5). My jobs rows show the pickup place (F9).
- `AuthProvider`: after the server refuses a session and the app signs out, the same 401 no longer leaves an
  error behind, for the profile refresh and the other signed-in calls (#36).
- Goldens: the offer page and My jobs, both languages.

## Decisions taken
- A new field, not `suggested_price`: existing unit and e2e tests fix that one as transport-only and as 0
  before acceptance. `booked_distance`, escrow and settlement are unchanged.
- A named recipient without a phone stays as booked: the customer's number is not put under another name.
- An offered courier who has not accepted gets no customer contact.

## Follow-ups / out-of-lane findings
- When the courier confirms "Delivered, collected X" without typing an amount, the server records its own
  figure, which can be higher than X when the GPS trail is longer than the booked trip (ADR-0007). The app
  part sends the amount shown.
- Booking a delivery now makes one more Google Routes call when the Maps key is set (transport with a
  proposed price already made it).

- Not built, new features: rating the customer and chat from history (F8), the courier's own rating and net
  earnings (B3, needs an owner decision), withdrawing a cancellation request (F5, needs a server route).

## Verification
- `make check` (Mongo 7, Redis 7) passed before the commit. The cloud container cannot reach `vuln.go.dev`,
  so the pinned `govulncheck` read the same database from its public bucket
  (`-db https://storage.googleapis.com/go-vulndb`).
- App part: `make check` passed before the commit; new tests for each change above, including a stored session the
  server refuses.
- New tests: `courier_price_contact_test.go` (offer, acceptance, contact window).

## Unverified
- `tests/e2e` was not run: it needs the staging stack (Release Gate E2E). No route changed; fields are additive.

## Open questions
- none
