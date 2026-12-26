# Worklog: NTF-SIGN-OUT — the next account does not see the previous one's notifications

## Task and scope
- Task ID: NTF-SIGN-OUT
- Item IDs covered: none (follow-up from SMOOTH-UX)
- Allowed paths: `frontend/lib/providers/notifications_provider.dart`, its tests, this file
- Agent branch: `claude/notifications-sign-out`, created from `logic-exploitation`

## Decisions taken
- `unsubscribe()` (every sign-out path calls it) empties the list, and answers to requests sent before it are dropped.

## Changes per commit (message only — NO SHAs)
1. `fix(notifications): signing out empties the list for the next account`

## Verification
- `test/providers/notifications_sign_out_test.dart`: 7 tests, all failing before the fix and passing after it
- `make check` — PASS

## Unverified
- Not run on a real phone.

## Follow-ups / out-of-lane findings
- none

## Open questions
- none
