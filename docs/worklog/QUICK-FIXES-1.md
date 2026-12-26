# Worklog: QUICK-FIXES-1 — clean shutdown, stream heartbeats, vet warnings

## Task and scope
- Task ID: QUICK-FIXES-1
- Item IDs covered: none (open items recorded in `AI_CONTEXT.md`, HUB-STOP, SSE-RECONNECT, CI-GATES and PAY-BYPASS-ENV)
- Branch: `claude/quick-fixes`, created from `logic-exploitation`

## Decisions taken
- One helper, `handlerutil.ServeTLS`, stops api-gateway, auth-service, user-service and notification-service: no new
  connections, then up to 7 s for the requests in flight, then the stores close. Docker kills at 10 s. chat-service keeps
  its own steps (HUB-STOP).
- Open notification streams do not hold up the shutdown. They are broken, not ended normally, because app versions
  before SSE-RECONNECT connect again only after a broken connection.

## Verification
- `make check`: PASS before each commit.
- `serve_test.go`: a request in flight gets its answer, a stuck one is dropped after the limit, an open stream breaks.

## Unverified
- `docker stop` of the built containers, and a phone against a real server.

## Follow-ups / out-of-lane findings
- none

## Open questions
- none
