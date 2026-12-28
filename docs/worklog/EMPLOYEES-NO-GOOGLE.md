# Worklog: EMPLOYEES-NO-GOOGLE — no Google button in the Employees app

## Task and scope
- Task ID: EMPLOYEES-NO-GOOGLE
- Item IDs covered: issue #12
- Allowed paths: `frontend/lib/services/social_sign_in.dart` and its test, the two social sign-in guides
- Branch: claude/employees-no-google, created from logic-exploitation

## Decisions taken
- Owner decision (2026-12-28): the button goes from Employees and stays in the customer app and the Console. Only an owner can add staff, so the button looked like a sign-up nobody may use.
- Dart only, so that it can reach installed apps as a Shorebird patch. Build settings and native files are untouched.
- The server keeps its rules for the Employees app: they give nobody an account, and phones may still run the build that has the button.
- The Google Cloud clients of Employees are kept. They are harmless and make it easy to go back.

## Changes per commit (message only — NO SHAs)
1. `feat(auth): no Google button in the Employees app (#12)`

## Verification
- `make check` before the commit — PASS

## Unverified
- The patch itself on a phone.

## Follow-ups / out-of-lane findings
- The comment above `social_id` in `frontend/fastlane/Fastfile` stays true: the client ID still goes into every build, Employees ignores it.

## Open questions
- none
