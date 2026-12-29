# Worklog: MONGO-USERS — one MongoDB user per service

## Task and scope
- Task ID: MONGO-USERS
- Item IDs covered: SEC-17 (`docs/audit/REBASELINE-2026-10.md`)
- Allowed paths (lane from the task prompt): the compose files, the `.env` examples, `infrastructure/deploy/mongo-users.sh`, `scripts/test_mongo_users.sh`, `docs/runbooks/MONGO-USERS.md`, one note in `docs/runbooks/BACKUP-RESTORE.md`, this file. `infrastructure/**` is a hot path; the owner asked for this task.
- Agent branch: `agent/MONGO-USERS-mongo-user-per-service`, from the integration branch with PR 142 in it.

## Decisions taken
- Every service reads `${<NAME>_MONGO_URI:-${MONGO_URI}}`. A release with this change alone alters nothing; each service is switched, and switched back, alone through `.env`.
- Users live in `admin` with the role `readWrite` on one database. The code needs no more: indexes, `$lookup` inside `user_db`, no other database, no `listDatabases`. The transactions of user-service ask for no extra role.
- `mongo-users.sh` makes the passwords on the server, never prints them, and passes them to the container through stdin. `create` can run again at any time: it takes the passwords from `.env`, so it also repairs the users after a restore.
- `create` stops when a database is empty or missing, because that means a wrong name. A fresh installation therefore starts on `MONGO_URI` and is switched later.
- Root stays for the backup, the restore, the health check and the script. `MONGO_URI` stays in `.env` as the way back and for the deploy preflight.
- `docs/DEPLOYMENT.md` and `deploy.yml` were left alone: open work edits both.

## Changes per commit (message only — NO SHAs)
- feat(infra): give each service its own MongoDB user (SEC-17)

## Verification
On a throwaway copy of `docker-compose.prod.yml` (other names, ports and volumes, the same memory limits and Mongo 7.0.50, weft chat built from the pinned revision), with the data the live e2e suite creates:
- New compose file without the new variables: no container was recreated.
- `tests/e2e` as root and again as the five users: 183 passed and 8 failed both times, the same tests. The 8 are not about MongoDB users (they fail as root too).
- No `not authorized` or `AuthenticationFailed` in any service log after the switch.
- Switching all five at once: 502 for 1.8 s.
- `disable` and `enable` again: both worked, `.env` kept its mode and other lines.
- `mongorestore --drop` of a dump over a state with one user missing and one with another password: users and document counts were as in the dump, all services started.
- All five users missing: user-service did not start; after `create` and a restart it did. A gateway that kept running through a dropped and created user answered 503 until its restart (in the runbook).
- Changing one service's password as in the runbook.
- `scripts/test_mongo_users.sh`, `scripts/compose-validate.sh`, `shellcheck`.

## Unverified
- Nothing was run on the production server. The database names there come from its `.env`; `create` checks them.
- `backup.sh` itself was not run against the new users; the dump used the same sidecar command and root user.
- The trial ran on the developer machine; the gap on the server can be longer.

## Follow-ups / out-of-lane findings
- Link the runbook from `docs/DEPLOYMENT.md` (section on `.env`) once the open edits there are merged.

## Open questions
- none
