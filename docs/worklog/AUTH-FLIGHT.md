# Worklog: AUTH-FLIGHT — Sign-in journey with the pigeon

## Task and scope
- Task ID: AUTH-FLIGHT
- Item IDs covered: none (owner request; the owner approved the prototype and picked the 3 second intro)
- Allowed paths (lane): `frontend/lib/**`, `frontend/test/**`, `docs/design/DESIGN_SYSTEM.md`, this file
- Agent branch: `claude/project-thread-oicgre` (cloud session branch), created from the MOTION-1 branch (it uses `QdMotion`)

## Decisions taken
- Launch: the pigeon flies one loop and cuts the circle out; the circle becomes the one of the sign-in page. A tap skips it. A slow session restore shows a spinner after the intro.
- A signed-in user gets the intro at every cold start too, with "أهلاً يا <name>" in the circle, which opens into the home screen as after a sign-in (owner request; the earlier request for a faster start was about performance, not the animation). Home is built from the first frame, so it loads behind the animation, and it is painted only when the circle opens. About 3.5 s in all, home shows after about 2.5 s, a tap skips it; with animations off home opens at once. A signed-out user gets the intro into the sign-in page as before.
- The native launch screens are plain Ink without the mark, so no icon shows before the first screen. This undoes the splash mark of the brand fix, on the owner's request. Android 12+ always draws its own launch screen; its icon is set to transparent.
- While the stored session is read the app shows the same plain Ink; a spinner only after 1.2 s.
- Signed-out pages are always on the dark palette with white fields; the theme button there still sets the theme of the app.
- The pigeon stands on the field in use, then on the button; the ring around the circle fills with the finished fields (it replaces the step bar of the password reset).
- After sign-in the circle says hello and the pigeon pulls the first name to the line above the title of the home screen (`ArrivalName`, in all three apps; the owner's line keeps the whole name). If a courier opens on an offer or a running job there is no such line, and the name leaves with the pigeon.
- A failure is a white bubble that drops out of the circle (`AuthError`): the ring turns red, the circle shakes once, and the pigeon goes to the first refused field. The email change sheet keeps `QdBanner`.
- New Arabic copy of this journey is gender neutral; there is no gender field.
- The location request of the customer home screen waits until the welcome is over.
- Arabic home title is now "هنبعت إيه النهارده؟" (it was "عايز تبعت إيه النهارده؟").
- The customer app no longer shows a subtitle on sign-in; the two staff apps keep theirs.
- With "remove animations" on, everything shows its end state and the welcome is left out.
- The circle takes its size from the room that the form leaves on the screen, system bars included, on every signed-out page: as large as the width allows, never under 96 dp across. Only then does a page scroll. An error message or the keyboard does not resize it. (Owner request: the drawing did not follow the screen as everything else does.)
- No new package, image or video file.

## Unrelated shared-widget fix
- `QdTextField`: new optional `onInk`, `done` and `boxKey`. `QdOtpInput`: new optional `onInk`. The defaults keep the old look, and no other screen passes them.

## Changes per commit (message only — NO SHAs)
1. `feat(AUTH-FLIGHT): sign-in journey with the pigeon`
2. `merge: bring logic-exploitation into AUTH-FLIGHT` (one conflict in `social_signup_page.dart`; the owner approved it)
3. `fix(AUTH-FLIGHT): name lands on staff home screens, no icon before the app`
4. `fix(AUTH-FLIGHT): the circle fits the screen by itself`
5. `fix(AUTH-FLIGHT): the keyboard does not resize the circle`
6. `refactor(AUTH-FLIGHT): the drawing size rule is in the design system` (`qdArtScale` in `frontend/lib/ui/art_fit.dart`; same sizes, no golden image changed)
7. `feat(AUTH-FLIGHT): the pigeon greets a signed-in user at launch`

## Verification
- `SCOPE_BASE=origin/logic-exploitation make check` — PASS before the commit
- Frames of the whole journey (Arabic light, English dark, errors, large text, signed-in launch) were rendered in the test runner and looked at.
- Golden images of the signed-out screens and the customer home screen were regenerated on purpose.

- The Android launch resources were compiled and linked with aapt2 8.7.3: the Android 12+ theme, light and night, resolves to the plain Ink background and the transparent icon.
- Golden images of the owner and courier home screens were regenerated on purpose (the name line).
- Sign-in in the three apps, Arabic and English, 28 dp top bar: no scrolling at 360x720, 360x800 (48 dp bottom bar), 393x851, 412x915 and 800x1280. At 360x640 it still scrolls 52 dp in the customer app and 36 dp in the Console, both with the Google button; the Employees app does not scroll.
- The five sign-in golden images were regenerated on purpose.

## Unverified
- Nothing was run on a real phone: smoothness on a cheap phone, the on-screen keyboard, iOS, and the hand-over from the native launch screen.

## Follow-ups / out-of-lane findings
- none

## Open questions
- none
