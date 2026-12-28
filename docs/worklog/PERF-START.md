# Worklog: PERF-START — faster opening and less memory in the three apps

## Task and scope
- Task ID: PERF-START
- Item IDs covered: none (owner request: the apps open slowly; improve memory and performance)
- Allowed paths: `frontend/lib/**` except the launch screens, `launch_splash.dart`, `auth_gate.dart` and `auth/flight/` (another task owns them), `frontend/test/**`, this file. No new dependency.
- Agent branch: `claude/project-thread-h73jty`, created from `logic-exploitation`

## Decisions taken
- Firebase starts after the first frame and nothing on screen waits for it. Before, `main()` waited for it, for up to 5 seconds. Its time limit is now 20 seconds, because nobody waits.
- `PushNotificationService` and `NotificationTapRouter` wait for Firebase themselves (`ready`). The permission prompt also works when push becomes available after the shell opened.
- `MyApp` rebuilds, and opens the notification stream, only when the session changes, not on every `AuthProvider` notification.
- The home screen reuses the profile request of the restored session (`AuthProvider.refreshProfileOnOpen`), and asks again if it failed.
- Service photos are decoded near their tile size, and chat photos at their shown height. At most 40 service photos stay in memory.
- The owner's orders list builds only the rows near the screen. Five `own_orders*` goldens change by about 120 pixels in the rounded corners.

## Changes per commit (message only — NO SHAs)
1. `perf(PERF-START): open without waiting for Firebase, and use less memory`

## Verification
- `make check` — PASS before the commit
- Measured in tests, before and after:
  - First frame with Firebase simulated at 4 s: 4000 ms before, 0 ms after.
  - Requests in the first 6 s of a restored session: profile 2 before, 1 after; notification history 2 before, 1 after.
  - A 1600 x 1600 service photo on the booking page: 10,240,000 bytes decoded whole (calculated), 30,976 bytes after.
  - Owner orders, 100 in the list: the old layout built all 100 rows (read in the code), 13 after.
- All goldens regenerated with the CI Flutter version: only the five `own_orders*` files changed, by at most 7 of 255 per colour in the one compared.

## Unverified
- Not run on a real phone: opening time and memory there are not measured. The numbers above come from tests with a simulated Firebase delay and server.

## Follow-ups / out-of-lane findings
- The activity log and the courier's finished jobs still build all their rows at once.

## Open questions
- none
