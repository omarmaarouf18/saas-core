# Worklog: SSE-RECONNECT — live notifications come back after any disconnect

## Task and scope
- Task ID: SSE-RECONNECT (follow-up of SSE-REPLAY, approved by the owner)
- Item IDs covered: none
- Allowed paths (lane): `frontend/lib/core/sse_stream.dart`, `frontend/lib/providers/notifications_provider.dart`, `frontend/test/core/sse_stream_test.dart`, `frontend/test/providers/sse_resume_test.dart`, this file
- Branch: claude/sse-reconnect, created from logic-exploitation

## Cause (reproduced against flutter_client_sse 2.0.3 and a local server)
- Broken connection: the package reconnects after 5 s.
- Stream ended normally by the server: it never reconnects and reports neither an error nor the end, so the app looks connected.
- Reconnect answered by a 502 with an empty body: the same, it stays disconnected.
- Sign-out: closing its HTTP client counts as a network error, so 5 s later it opens a new connection with the signed-out session's URL.

## Decisions taken
- The package has no hook for any of these, so `openSseStream` (`frontend/lib/core/sse_stream.dart`) replaces `SSEClient.subscribeToSSE` behind the provider's existing `sseStreamSource` seam. It reconnects whatever ended the connection, waiting 5 s and doubling up to 60 s until an event arrives, and stops when the subscription is cancelled.
- `Last-Event-ID` (SSE-REPLAY) works as before: the header map is read again for each attempt.
- 401 and 403 end the stream. The provider asks for the history, which refreshes an expired token or signs the user out, and opens the stream at once if the app then holds another token. If the token is unchanged, it is offered again every 60 s until sign-out: notification-service also answers 403 to a valid token while it cannot check it (the denylist check fails closed when Redis is unreachable).
- Interruptions stay silent in the UI, as before.
- `flutter_client_sse` stays in `pubspec.yaml`, for its `SSEModel` and request-type enum only: `pubspec` is a hot path. Removing it can be a later cleanup.

## Changes per commit (message only — NO SHAs)
1. `fix(SSE-RECONNECT): reconnect the notification stream however it ends`
2. `fix(SSE-RECONNECT): keep trying after a refused token that is still valid`

## Verification
- `make check`: PASS before the commit (`govulncheck`, where it runs, reads the public bucket of the same database, as in SEC-WEFT-BACKPORT).
- `sse_stream_test.dart` uses real local HTTP connections: normal end, broken connection, 502 and 503 while restarting, 401, 403, cancelling while connected and while waiting.

## Unverified
- Not tried on a device, nor against a real restart of the deployed services.

## Follow-ups / out-of-lane findings
- A connection that dies silently (for example a phone changing networks) is noticed only when the operating system reports it: the server writes nothing on an idle stream. A server heartbeat comment every 15 s plus a client idle timeout would close this.

## Open questions
- none
