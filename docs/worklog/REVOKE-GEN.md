# Worklog: REVOKE-GEN — revoked tokens stay revoked when Redis loses its data

## Task and scope
- Task ID: REVOKE-GEN
- Item IDs covered: none
- Allowed paths: `shared/infra/jwtutil/**`, `services/auth-service/{cmd,internal/store}/**`, `docs/DEPLOYMENT.md`, `docs/runbooks/BACKUP-RESTORE.md`, `docs/APPLICATION_MAP.md`, this file
- Agent branch: agent/REVOKE-GEN-revocation-store-generation, created from logic-exploitation (8d2be0f1)

## The problem
Revocations live only in Redis (`jwt:denylist:*`, `jwt:invalidated_before:*`). If Redis came back empty, a token revoked by a password reset or a logout was accepted again, and could be refreshed for up to 7 days after it expired. Suspended accounts could not refresh: `Refresh` reads the account.

## Decisions taken
- Same key and meaning as the weft chat, which already uses `jwt:store_generation` on the same Redis.
- The first deployment signs nobody out: auth-service writes `1`, which refuses nothing. It writes the current second only if the marker was there before; it remembers that in MongoDB (`service_state`).
- A service that has never seen the marker refuses nothing because of it, so the start order of the saas-core services does not matter.
- The marker is read in one `MGET` with the per-user key: no extra round trip per request.
- A token issued in the same second as the loss is refused too; its holder signs in again.

## Redis step before the release
In `docs/DEPLOYMENT.md`, "Revocation marker in Redis": read the marker, and set it to `1` with `NX` if it is missing. If it is missing and the chat gets there first, everyone signs in again once.

## Changes per commit (message only — NO SHAs)
1. `fix(REVOKE-GEN): refuse old tokens when Redis lost the revocation list`

## Verification
- `make check` — PASS (it is what lets this be committed)
- With the check taken out of `ValidateToken`, `TestLostRevocationsStayRevoked`, `TestExistingMarkerCounts` and `TestUnreadableMarkerIsALoss` fail.

## Unverified
- The marker's value on the production Redis: not read, no access from here.
- Not run together with the weft chat container; the shared meaning of the key was read from weft's code.
- Whether sockets and streams that are already open close when the marker is deleted.

## Follow-ups / out-of-lane findings
- Losing some keys while the marker survives is not detected. `noeviction` and AOF, both set in the production compose file, guard against it.

## Open questions
- none
