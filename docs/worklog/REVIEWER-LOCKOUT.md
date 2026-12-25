# Worklog: REVIEWER-LOCKOUT — customers must not trip the reviewer lockout

## Task and scope
- Task ID: REVIEWER-LOCKOUT
- Item IDs covered: none (found during issue #41)
- Allowed paths: `services/chat-service/internal/handlers/**`,
  `services/auth-service/internal/handlers/**`, `docs/api/ADMIN_API.md`, `docs/worklog/REVIEWER-LOCKOUT.md`
- Branch: claude/reviewer-lockout, created from logic-exploitation

## Decisions taken
- chat-service tried every customer JWT as a reviewer token first. auth-service counts each refusal against
  the caller's IP and locks it for 5 minutes after three, so three customers opening a chat locked the
  reviewers out of it. A token shaped like a JWT is now refused before the call, as the weft port does.
- auth-service counts failures relayed under the `chat-service` certificate per end client, on keys of their
  own, and leaves them out of the global ceiling. With the ceiling, about seven addresses sending made-up
  tokens to the public chat would have locked every reviewer on the platform. The per-token key stays.
- The certificate decides, even when the caller also sends the internal token, so saas-core's own
  chat-service is treated the same way.

## Changes per commit (message only — NO SHAs)
1. `fix(REVIEWER-LOCKOUT): never try a customer JWT as a reviewer token`
2. `fix(REVIEWER-LOCKOUT): count refused chat tokens per client, not globally`

## Verification
- `TestUserJWTNeverReachesReviewerVerify`: fails on the old code for the WebSocket, history and attachment
  paths, passes with the fix.
- `TestRelayedReviewerFailuresStayWithTheirClient`: fails on the old code, passes with the fix.
- `make check`: see the commit; `make commit` refuses without a passing one.

## Unverified
- `tests/e2e` was not run locally (staging stack).

## Follow-ups / out-of-lane findings
- Production runs the weft port, which already refuses JWTs but sends any other unknown token to auth-service
  without the client's IP. Until weft sends `X-Console-Client-IP`, those failures share one key: made-up
  tokens can still lock reviewers out of the chat, but no longer out of the console. The weft change is
  separate, and the two can deploy in any order.
- saas-core's own chat-service (not in production) does not send the client's IP on its public routes either.

## Open questions
- None. The owner approved this fix in saas-core and weft; deploying stays with the owner.
