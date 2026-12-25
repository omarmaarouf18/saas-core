# Worklog: HUB-STOP — context and stop path for the chat hub

## Task and scope
- Task ID: HUB-STOP
- Item IDs covered: GitHub issue #24
- Allowed paths: `services/chat-service/**`, `docs/adr/0005-realtime-hub-horizontal-scaling.md`, this file
- Agent branch: claude/hub-stop-24, created from logic-exploitation (cloud session, delivered as a pull request)

## Decisions taken
- The design is in the ADR-0005 addendum of 2026-12-25.
- `main` now waits for its shutdown steps. Without that, a stop path in the hub would have had no effect in
  production: the process could exit before the hub was closed.
- `Client.TrySend` replaces plain sends on `Client.Send`. The read pump could answer a client that the hub had
  just closed (shutdown, or a suspended user), and a send on a closed channel panics the whole process.
- `Register`, `Unregister` and `Broadcast` stay exported, so the non-blocking sends in `admin_tickets.go` and
  most existing tests are unchanged.

## Changes per commit (message only — NO SHAs)
1. `docs(HUB-STOP): ADR-0005 addendum, stopping the chat hub`
2. `fix(HUB-STOP): give the chat hub a context and a stop path`

## Verification
- All chat-service tests with `-race`, Mongo 7 and Redis 7: pass. New tests: `hub_stop_test.go` and
  `TestWebSocket_ShutdownFlushesAndWaits`.
- The built service, started locally and sent SIGTERM: it logs `Shutdown complete` and exits 0.
- `make check`: pass before each commit. The cloud container cannot reach `vuln.go.dev`, so the pinned
  `govulncheck` read the same database from its public bucket (`-db https://storage.googleapis.com/go-vulndb`).

## Unverified
- Shutdown of the built container under `docker stop`, and `tests/e2e` (they run in Release Gate E2E).

## Follow-ups / out-of-lane findings
- `api-gateway`, `auth-service`, `user-service` and `notification-service` have the same early exit in `main`:
  `ListenAndServeTLS` returns when `Shutdown` starts, so in-flight requests can be cut off. Not fixed here.
- When folding: remove the `Hub.Run()` line from the known gaps in `AI_CONTEXT.md`.

## Open questions
- none
