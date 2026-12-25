# Worklog: SSE-REPLAY — replay missed notifications on SSE reconnect

## Task and scope
- Task ID: SSE-REPLAY (GitHub issue #25)
- Item IDs covered: none
- Allowed paths (lane): `services/notification-service/**` except `go.mod` / `go.sum`, `docs/worklog/SSE-REPLAY.md`
- Branch: claude/sse-replay-25, created from logic-exploitation at c668033d

## Decisions taken
- Every `notification` event now has an SSE `id:`. The value is `<unix ms>.<notification id>`, opaque to clients. It carries the timestamp so that a replay still works after the user deleted the last notification they received (a direct notification is hard-deleted), or after it expired.
- The `connected` event of a new stream carries an id too (`<unix ms>`), so a client that drops before its first notification can resume. On a resumed stream it carries none: a connection lost mid-replay must not skip the rest of the gap.
- A replay comes from the history collection under `UserNotificationFilter`, so it has the recipient-first scoping of issue #8. Notifications already read or dismissed (for example on another device) are not replayed.
- Order: register in the hub, read the store, write the replay oldest first, then the live events. Senders persist before they broadcast, so nothing falls between the two; a notification found in both places is sent once.
- One replay is capped at the newest 100; older ones stay in the history.
- Without a usable store, or when the query fails (3 s limit), the stream goes on live as before.
- A missing or foreign `Last-Event-ID` means no replay, as before.

## Changes per commit (message only — NO SHAs)
1. `feat(SSE-REPLAY): replay missed notifications on Last-Event-ID`

## Verification
- `make check`: PASS before the commit, with MongoDB 7 and Redis running. The cloud container cannot reach `vuln.go.dev`, so the pinned `govulncheck` read the same database from its public bucket (`-db https://storage.googleapis.com/go-vulndb`), as in SEC-WEFT-BACKPORT.
- New tests: `internal/hub/event_test.go`, `internal/handlers/stream_replay_test.go` (over a real HTTP stream), `TestMongoDB_ListUnreadSince` (real MongoDB).

## Unverified
- `tests/e2e` was not run locally (it runs only in Release Gate E2E). Its SSE reader already parses `id:` lines.

## Follow-ups / out-of-lane findings
- **The app does not send `Last-Event-ID` yet, so app users see no change until it does.** `flutter_client_sse` 2.0.3 exposes the event id, but its automatic reconnect repeats the original headers. It keeps the same header map, so `NotificationsProvider` can store each non-empty `event.id` in that map.
- The gateway's CORS `Access-Control-Allow-Headers` does not list `Last-Event-ID` (nor `Cache-Control`, which the app already sends on this request). This matters only for a fetch-based SSE client in a browser.
- The 15 s "heartbeat" in `Stream` only checks for a revoked user; it writes nothing to the connection, so it does not keep proxies from closing an idle stream.
- A `job_alert` sent live to one employee is stored without its `user_id` (existing behaviour), so a replay, like the history, gives it to every matching role in the tenant.
- Two notifications for one user that are persisted out of timestamp order can still be missed by a replay when the connection drops between them. They stay in the history.

## Open questions
- none

## App part (second pull request)
- Lane: `frontend/lib/providers/notifications_provider.dart`, `frontend/test/providers/sse_resume_test.dart`, this file. Branch: claude/sse-replay-app-25.
- `NotificationsProvider` remembers the last non-empty SSE event id and sends it as `Last-Event-ID`: on its own re-init, and on the reconnect `flutter_client_sse` does by itself after a network error (it reads the same header map again, so the provider updates that map). This closes the first follow-up above.
- Signing out (`unsubscribe`) forgets the id. The id is not saved on the device: a cold start loads the history, as before.
- The third test in `sse_resume_test.dart` runs the real `flutter_client_sse` against a local server that breaks the connection. It takes about 5 s, the package's fixed retry delay, and fails if an upgrade stops sharing the header map.
- Commit: `feat(SSE-REPLAY): the app resumes the notification stream with Last-Event-ID`

### Follow-ups
- From reading `flutter_client_sse` 2.0.3 (not tested): it reconnects only after a network **error**. When the server ends the stream normally (for example a service restart that closes streams cleanly), the package neither reconnects nor tells the provider, so the app stays without live notifications until it is restarted or the user signs in again. Push and the history still work. This was so before this task; the replay cannot help there until the app reconnects.
