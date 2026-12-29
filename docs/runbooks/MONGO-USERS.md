# One MongoDB user per service

Today every service signs in to MongoDB as root. A hole in any one of them opens
every database. After this change each service has a user that can read and write
its own database and nothing else (SEC-17).

| Service | User | Variable in `.env` | Database |
|---|---|---|---|
| api-gateway | `svc_gateway` | `GATEWAY_MONGO_URI` | `gateway_db` |
| auth-service | `svc_auth` | `AUTH_MONGO_URI` | `AUTH_MONGO_DATABASE`, else `auth_db` |
| user-service | `svc_user` | `USER_MONGO_URI` | `USER_MONGO_DATABASE`, else `user_db` |
| notification-service | `svc_notification` | `NOTIFICATION_MONGO_URI` | `NOTIFICATION_MONGO_DATABASE`, else `notification_db` |
| chat-service (weft) | `svc_chat` | `CHAT_MONGO_URI` | `MONGO_INITDB_DATABASE` (`saas_platform`) |

- The users have the role `readWrite` on that one database, and no other role.
  It covers everything the services do, their indexes included. No service reads
  another service's database.
- A service whose variable is missing from `.env` uses `MONGO_URI` (root), as
  before. So a release with this change alters nothing until step 3, and each
  service can be switched, and switched back, alone.
- Root stays. The backup, the restore, the Mongo health check and
  `mongo-users.sh` need it. `MONGO_URI` also stays in `.env`: it is the way back,
  and the deploy preflight reads it.
- The passwords are made on the server and live only in `/home/deploybot/.env`.
  The daily backup covers that file, encrypted. Never copy one into a chat,
  a ticket or this repository.

## Switch

Before: the release with `GATEWAY_MONGO_URI` in its compose file is live, and
last night's backup succeeded (`systemctl status quickdelivery-backup.service`).
Pick a quiet hour. Work on the VM in a root shell (`sudo -i`).

1. Copy `infrastructure/deploy/mongo-users.sh` of the live release to the VM, for
   example to `/root/mongo-users.sh`, and run `chmod 700` on it.

2. **Create the users.** This changes no service and stops nothing:

   ```bash
   /root/mongo-users.sh create
   ```

   Expect five lines like `created svc_auth: reads and writes auth_db (9
   collections), every other database refused`. The script signs in as each user
   and tries the other databases before it prints that. If it says that a
   database is empty or missing, the name in `.env` is not the one the service
   uses: stop and find out why.

3. **Switch one service first**, the one that matters least:

   ```bash
   cp -p /home/deploybot/.env /home/deploybot/.env.before-mongo-users
   /root/mongo-users.sh enable NOTIFICATION
   cd /home/deploybot/actions-runner/_work/saas-core-deploy/saas-core-deploy
   docker compose --env-file .env up -d --no-deps notification-service
   /root/mongo-users.sh status
   docker logs --since 2m saas-notification-service
   ```

   `status` must say `running with: svc_notification`, and the log must show a
   normal start. A wrong password or user makes the service exit at once with
   `AuthenticationFailed`; a missing permission shows as `not authorized on`.

4. **Switch the rest:**

   ```bash
   /root/mongo-users.sh enable
   docker compose --env-file .env up -d --no-deps api-gateway auth-service user-service notification-service chat-service
   /root/mongo-users.sh status
   ```

   The API does not answer while the containers are recreated. In the local
   rehearsal that took about 2 seconds. Open live connections drop and the apps
   reconnect.

5. **Check** in the app: sign in, open the orders, send a chat message, and open
   the versions page in the console. After an hour look for refusals:

   ```bash
   for s in api-gateway auth-service user-service notification-service chat-service; do echo "$s: $(docker logs --since 1h saas-$s 2>&1 | grep -ciE 'not authorized|AuthenticationFailed')"; done
   ```

6. After a few good days delete `/home/deploybot/.env.mongo-users` and
   `/home/deploybot/.env.before-mongo-users`. Both hold passwords. `.env` keeps
   what is needed.

## Go back

For one service (its name as in step 3) or, without a name, for all:

```bash
/root/mongo-users.sh disable AUTH
docker compose --env-file .env up -d --no-deps auth-service
```

The service is on `MONGO_URI` again after the restart. The data is not touched in
either direction, and the users can stay. `enable` switches forward again.

A rollback to a release from before this change also goes back to root by itself:
its compose file does not read the new variables.

## Backup and restore

- **Backup:** nothing changes. It uses root and includes the users.
- **Restore:** the archive also holds the users as they were that day. Run
  `mongo-users.sh create` after every restore into production, before the
  services start. It puts back users that are missing and sets the passwords
  from `.env`.
- A service that is running when `create` prints `created` for its user (not
  `updated`) needs a `docker restart`: its open connections belonged to the user
  that is gone, and its database calls fail until then.

## Later changes

- **New password for a service:** `disable` it, recreate it, delete its line from
  `.env.mongo-users`, then `create`, `enable` and recreate it.
- **New root password** (`docs/DEPLOYMENT.md`): the services do not notice any
  more. Still change `MONGO_URI` in `.env`, or the way back is broken.
- **A service gets a new database, or a new service needs MongoDB:** add it to
  `SERVICES` in `mongo-users.sh` and to the three compose files.
  `scripts/test_mongo_users.sh` fails when they disagree.
