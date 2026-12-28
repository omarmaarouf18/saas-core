# Worklog: AUTH-FLIGHT — Sign-in journey with the pigeon

## Task and scope
- Task ID: AUTH-FLIGHT
- Item IDs covered: none (owner request; the owner approved the prototype and picked the 3 second intro)
- Allowed paths (lane): `frontend/lib/**`, `frontend/test/**`, `docs/design/DESIGN_SYSTEM.md`, this file
- Agent branch: `claude/project-thread-oicgre` (cloud session branch), created from the MOTION-1 branch (it uses `QdMotion`)

## Decisions taken
- Launch: the pigeon flies one loop and cuts the circle out; the circle becomes the one of the sign-in page. A tap skips it. A slow session restore shows a spinner after the intro.
- A signed-in user sees only the loop, then the circle opens into the home screen, without a greeting.
- Signed-out pages are always on the dark palette with white fields; the theme button there still sets the theme of the app.
- The pigeon stands on the field in use, then on the button; the ring around the circle fills with the finished fields (it replaces the step bar of the password reset).
- After sign-in the circle says hello and the pigeon pulls the first name to a new line above the title of the customer home screen. The owner and courier home screens have no such line: there the name leaves with the pigeon.
- A failure is a white bubble that drops out of the circle (`AuthError`): the ring turns red, the circle shakes once, and the pigeon goes to the first refused field. The email change sheet keeps `QdBanner`.
- New Arabic copy of this journey is gender neutral; there is no gender field.
- The location request of the customer home screen waits until the welcome is over.
- Arabic home title is now "هنبعت إيه النهارده؟" (it was "عايز تبعت إيه النهارده؟").
- The customer app no longer shows a subtitle on sign-in; the two staff apps keep theirs.
- With "remove animations" on, everything shows its end state and the welcome is left out.
- No new package, image or video file.

## Unrelated shared-widget fix
- `QdTextField`: new optional `onInk`, `done` and `boxKey`. `QdOtpInput`: new optional `onInk`. The defaults keep the old look, and no other screen passes them.

## Changes per commit (message only — NO SHAs)
1. `feat(AUTH-FLIGHT): sign-in journey with the pigeon`
2. `merge: bring logic-exploitation into AUTH-FLIGHT` (one conflict in `social_signup_page.dart`; the owner approved it)

## Verification
- `SCOPE_BASE=origin/logic-exploitation make check` — PASS before the commit
- Frames of the whole journey (Arabic light, English dark, errors, large text, signed-in launch) were rendered in the test runner and looked at.
- Golden images of the signed-out screens and the customer home screen were regenerated on purpose.

## Unverified
- Nothing was run on a real phone: smoothness on a cheap phone, the on-screen keyboard, iOS, and the hand-over from the native launch screen.

## Follow-ups / out-of-lane findings
- none

## Open questions
- none
