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
- The server writes `: heartbeat` on every open stream every 30 s and announces it in `X-Heartbeat-Seconds`. The app treats
  three missing heartbeats as a dead connection. Without the header, as with an older server, it waits as before.
- The heartbeat is one comment line without a blank line, because older apps turn a blank line into an empty event.
- `go vet` warned about responses used before their error was checked in two contract tests. They now check first.
- The `.env.example` comment on the payment bypass now says what the code does.

## Verification
- `make check`: PASS before each commit.
- `serve_test.go`: a request in flight gets its answer, a stuck one is dropped after the limit, an open stream breaks.
- `stream_replay_test.go`: an idle stream sends heartbeats. `sse_stream_test.dart`: the app reconnects when they stop.
- `flutter_client_sse` 2.0.3, the client in older apps, run against a local server: heartbeats gave no event and no
  reconnect, the next event arrived whole, and a broken stream reconnected after 5 s.

## Unverified
- `docker stop` of the built containers, and a phone against a real server.

## Follow-ups / out-of-lane findings
- none

## Open questions
- none
