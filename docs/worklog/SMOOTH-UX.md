# Worklog: SMOOTH-UX — smoother customer, courier and owner apps

## Task and scope
- Task ID: SMOOTH-UX
- Item IDs covered: none (owner request: a smoother UI/UX, and actions that show at once and go back if the server refuses)
- Allowed paths: `frontend/lib/**`, `frontend/test/**`, this file. No redesign, no new dependency, no backend change.
- Agent branch: `claude/smooth-ux`, created from `logic-exploitation`

## Decisions taken
- Shown at once, sent after: rating, dismissing / clearing / reading all notifications, chat messages. On a refusal the screen goes back and a line offers a retry. Shared helper: `lib/ui/optimistic.dart`.
- Booking, accepting an order, pickup, delivery and cash still wait for the server.
- Marking one notification read on tap goes back silently on failure: nothing the user did is lost.
- Availability and saved addresses already answered at once; not changed. There is no favourites feature.
- The booking button is enabled before a drop-off is chosen and opens the drop-off picker (the two `cust_book` goldens changed for this).
- With location off, companies are listed around the last pickup point, and a banner says so.
- Couriers get vibration for a new offer, no sound (a sound needs a new asset or dependency).

## Changes per commit (message only — NO SHAs)
1. `feat(account): notifications answer at once and can be undone, sign-up keeps its form`
2. `fix(courier): notices survive the page change, new offers vibrate`
3. `feat(customer,owner): live orders, instant rating and chat, booking keeps its data`

## Verification
- `make check` — PASS before each commit
- `flutter analyze` — no issues
- Full Flutter suite on the merged tree — 1628 tests passed
- The courier notice tests (delivered, offer gone, notice above the button) fail with the previous `offer_page.dart` / `active_job_page.dart` and pass now.

## Unverified
- Not run on a real phone: vibration strength, returning from the background, and location timing are covered only by widget tests.
- Not run against a live server: refusals and lost connections are simulated by fakes.

## Follow-ups / out-of-lane findings
- `NotificationsProvider.unsubscribe()` keeps the listed notifications on sign-out, so another account on the same phone could see the old list until its own loads. Read in the code, not reproduced.

## Open questions
- none
