# COURIER-OFFER-REFRESH: a new offer opens by itself on the courier's phone

## What was wrong

Found by running the Employees app against the staging stack.

- The server announces an offer with a `job_offer` notification, but the
  courier shell refreshed only on `job_alert`. The offer stayed hidden until
  the courier pressed Refresh, and it expires after 60 seconds.
- The "new dispatch offer" notice covered Accept and Decline on the offer page
  for its first seconds.

## What changed

- `courier_shell.dart`: `job_offer` and `job_alert` both refresh the jobs. The
  refresh does not join one already in flight, which may predate the offer.
- The notice is shown only when the offer is not already on screen (another
  tab is open), and never for an offer that is already gone.

## Tests

Three new cases in `courier_shell_test.dart`: the offer opens by itself with
Accept free to tap, the notice shows on another tab, and an offer that is
already gone shows none. The Employees app was also run against the staging
stack from sign in to a delivered cash order.
