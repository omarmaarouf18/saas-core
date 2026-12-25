# Worklog: AUDIT-LOG-PAGES-APP — older entries in the owner activity log

## Task and scope
- Task ID: AUDIT-LOG-PAGES-APP
- Item IDs covered: issue #21 (app part; the server part is AUDIT-LOG-PAGES)
- Allowed paths: the owner activity log page and `owner_provider.dart` with their tests, this worklog
- Branch: claude/audit-log-load-more, created from logic-exploitation

## Decisions taken
- The activity tab loads the newest 50 entries. "Show older" loads the next 50 through `next_cursor`.
- The button is hidden once the oldest loaded entry is outside the chosen period: entries come newest first,
  so older pages add nothing to that period.
- A failed older page keeps the list and shows the error with a retry above the button.
- An older page that arrives after a refresh replaced the list is dropped.
- Against a server without paging the app behaves as before: it gets the whole log and shows no button.
- The label reuses `ntfShowOlder` and `ownLogActivityError`; no new text.

## Changes per commit (message only — NO SHAs)
1. `feat(AUDIT-LOG-PAGES-APP): load older activity log entries on request (#21)`

## Verification
- `flutter analyze`: no issues.
- `make check`: `make commit` refuses without a passing one; it runs the Flutter suite.

## Unverified
- Not run on a device or against the real server.

## Follow-ups / out-of-lane findings
- none

## Open questions
- none
