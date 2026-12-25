# Worklog: REVIEWER-LOCKOUT — customers must not trip the reviewer lockout

## Task and scope
- Task ID: REVIEWER-LOCKOUT
- Item IDs covered: none (found during issue #41)
- Allowed paths: `services/chat-service/internal/handlers/**`, `docs/worklog/REVIEWER-LOCKOUT.md`
- Branch: claude/reviewer-lockout, created from logic-exploitation

## Decisions taken
- chat-service tried every customer JWT as a reviewer token first. auth-service counts each refusal against
  the caller's IP and locks it for 5 minutes after three, so three customers opening a chat locked the
  reviewers out of it. A token shaped like a JWT is now refused before the call, as the weft port does.

## Changes per commit (message only — NO SHAs)
1. `fix(REVIEWER-LOCKOUT): never try a customer JWT as a reviewer token`

## Verification
- `TestUserJWTNeverReachesReviewerVerify`: fails on the old code for the WebSocket, history and attachment
  paths, passes with the fix.
- `make check`: see the commit; `make commit` refuses without a passing one.

## Unverified
- `tests/e2e` was not run locally (staging stack).

## Follow-ups / out-of-lane findings
- Production runs the weft port, which already refuses JWTs. It still sends any other unknown token to
  auth-service, and those calls also share one IP. In a scratch test, three made-up tokens from the
  chat-service certificate made auth-service answer 429 to a valid reviewer token. Nobody has to be signed in
  to send such tokens to `/chat/ws`. A fix needs both the weft port and auth-service.

## Open questions
- The owner has not approved pushing this fix, nor the follow-up above.
