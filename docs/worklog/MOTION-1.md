# Worklog: MOTION-1 — App animations

## Task and scope
- Task ID: MOTION-1
- Item IDs covered: none (owner request; the owner picked all 11 proposed motions)
- Allowed paths (lane): `frontend/lib/**`, `frontend/test/**`, `docs/design/DESIGN_SYSTEM.md`, this file
- Agent branch: `claude/project-thread-0qlkmj` (cloud session branch), created from `main`

## Decisions taken
- No new package and no video or image file; everything uses Flutter's own animation classes.
- All motion follows the phone's "remove animations" setting (Android) and "reduce motion" (iOS).
- Waiting pulses beat, then rest on a timer, so no frames are drawn between beats.
- The courier marker glides up to 400 m; a longer jump, another courier or the first point is shown at once.
- The delivered moment plays once per order while the app runs, and only within an hour of delivery.
- The company card grows into the booking page on Android; on iOS the page opens the same way and closes with the system swipe.
- The three golden files that show pulses run with motion off. No golden image changed, which also shows that the look with motion off is the old look.

## Changes per commit (message only — NO SHAs)
1. `feat(MOTION-1): motion tokens and moving shared widgets`
2. `feat(MOTION-1): animate the customer and courier screens`

## Verification
- `SCOPE_BASE=origin/main make check` — PASS before each commit (there is no `logic-exploitation` branch on the remote to compare with)
- Frames of the splash, home, company list, booking, order, rating and offer screens were rendered in the test runner and looked at.

## Unverified
- Nothing was run on a real phone: the courier marker and the offer's slide with real Google Maps, smoothness on a cheap phone, and iOS.

## Follow-ups / out-of-lane findings
- The played orders are kept in memory only: closing and reopening the app within an hour of delivery can play the delivered moment again.

## Open questions
- none
