# Worklog: LOGIN-SHORTEN — shorter sign-in pages in Console and Employees

## Task and scope
- Task ID: LOGIN-SHORTEN
- Item IDs covered: none
- Allowed paths (lane): `frontend/lib/features/auth/login_page.dart`,
  `frontend/lib/l10n/**`, `frontend/test/features/auth/**`, this worklog
- Branch: `claude/shorter-login`, created from `logic-exploitation` (f43f93e)

## Decisions taken
- The owner asked to drop text with no value from the Console and Employees
  sign-in pages: the line under the circle goes, and the staff note becomes
  one short line ("No account? Your company creates it.").
- So both staff pages fit a 360x800 phone with the Google button, the 8 dp
  gaps above and below "Forgot your password?" are dropped in the two staff
  apps only; the link's 48 dp touch target keeps the room. Waddify's page and
  its goldens are unchanged.

## Changes per commit (message only — NO SHAs)
1. `feat(auth): shorter sign-in pages in Console and Employees`
2. `docs(worklog): LOGIN-SHORTEN`

## Verification
- `make check` (scope: docgen frontend) — PASS, 1723 Flutter tests passed,
  run with Flutter 3.44.9 (the CI version).
- Scroll height of the sign-in page at 360x800, measured in a scratch widget
  test (not committed), Arabic and English the same:
  - Console with Google: 70 dp before, 0 after.
  - Employees with Google: 34 dp before, 0 after.
  - Both apps without Google: 0 before and after.

## Unverified
- Not checked on a real phone; the measurements come from widget tests with
  the bundled Readex Pro font.

## Follow-ups / out-of-lane findings
- Waddify's sign-in page still scrolls on a 360x800 phone when Apple and
  Google both show (iPhone); it was left as it is.

## Open questions
- none
