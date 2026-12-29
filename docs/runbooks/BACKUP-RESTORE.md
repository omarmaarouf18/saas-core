# Runbook: daily encrypted backups and restore (OPS-BACKUP)

Owner-only procedures for the production backup. The scripts and units live in
[infrastructure/deploy/backup/](../../infrastructure/deploy/backup/).

> [!NOTE]
> The agent that wrote this had no access to the VM or to Azure. Commands that
> run on the VM were tested locally (see `docs/worklog/OPS-BACKUP.md`), and the
> Azure Portal steps follow the Portal's documented menus, but nobody has
> clicked through them for this runbook yet. If a label differs, look for the
> nearest equivalent. If you are unsure, stop and ask before going on.

## What is backed up, where, how

| | |
| :--- | :--- |
| Schedule | daily at 03:30 Africa/Cairo, plus up to 20 min random delay (`quickdelivery-backup.timer`); a run missed while the VM was off happens at next boot |
| Mongo | `mongodump --archive --gzip` of every database, run in a short-lived `mongo:7` sidecar container that shares `saas-mongo`'s network (own 192 MiB memory cap; `--numParallelCollections=1`) |
| Volumes | `tar.gz` of `saas_platform_documents_data` (KYC/KYB/KYE documents: **personal data**), `saas_platform_weft_chat_data` (chat and ticket attachments of the weft chat port, BACKUP-WEFT-CHAT), `saas_platform_attachments_data` (attachments of the old chat-service, kept for a rollback) and `saas_platform_service_photos_data` (service photos, PROD-PHOTO-STORAGE), plus `caddy_data` (TLS certs, nice-to-have) when present, read through a read-only mount |
| Secrets | `/home/deploybot/.env` (holds `DOCUMENT_ENCRYPTION_KEY`, without which the volume backups are unreadable), copied byte for byte into `env-<stamp>.age`; its contents are never logged. A required artifact: a run without it fails (see "The secrets file in the backup" below) |
| Encryption | every artifact streamed into [`age`](https://age-encryption.org) to the public key in `backup-recipient.pub`. The private key is only on the owner's machine/offline media, **never on the VM** |
| Off-host | Azure Blob Storage, container in `quickdelivery-rg`, blob names `<vm hostname>/<UTC stamp>/<file>`, uploaded with plain `curl` (Put Blob) and a SAS that can only **create/write**: a compromised VM cannot read, list or delete old backups |
| Local | last 3 runs under `/var/backups/quickdelivery/<stamp>/` (encrypted files only) |
| Off-host retention | lifecycle rule: Cool after 7 days, delete after 30 days (step 4), optional immutability (step 5) |
| Integrity | `SHA256SUMS` per run (uploaded last: a run folder without it is incomplete) |
| Logs | journald, one line per step with size and duration: `journalctl -u quickdelivery-backup.service` |
| Failure signal | `/var/lib/quickdelivery-backup/FAILED` plus a `BACKUP FAILED: …` line that `systemctl status quickdelivery-backup.service` shows |

Files of one run (`<stamp>` = `YYYYMMDDTHHMMSSZ`, UTC):

```text
mongo-<stamp>.archive.gz.age
saas_platform_documents_data-<stamp>.tar.gz.age
saas_platform_attachments_data-<stamp>.tar.gz.age
saas_platform_weft_chat_data-<stamp>.tar.gz.age
saas_platform_service_photos_data-<stamp>.tar.gz.age
caddy_data-<stamp>.tar.gz.age
env-<stamp>.age
SHA256SUMS
```

### The secrets file in the backup (`env-<stamp>.age`)

Documents, attachments and service photos are stored AES-256-GCM encrypted with
`DOCUMENT_ENCRYPTION_KEY` (`shared/infra/storage`), which lives only in
`/home/deploybot/.env`. **Without that key the volume backups cannot be
read.** Since OPS-BACKUP-ENV every run therefore also stores the whole `.env`
(`DOCUMENT_ENCRYPTION_KEY`, `OTP_AES_KEY`, `JWT_SECRET`,
`INTERNAL_SERVICE_TOKEN`, `ADMIN_API_TOKEN`, the Mongo and Redis passwords, …),
encrypted to the same age recipient as the data. After losing the VM you then
need only the age private key to get everything back.

The trade-off, accepted by the owner: whoever holds the age private key can
now read **every production secret** as well as the data, and old versions of
the secrets stay in Blob Storage until the lifecycle rule deletes them (30
days, or later under immutability).

- **Still keep a copy of the whole `.env` in your password manager**, and
  update it whenever a secret changes. It is your fallback if the age key or
  the Blob account is lost.
- `restore.sh` decrypts `env-*.age` to a temp file with mode 600 and prints
  only its path, size and line count, never anything from its contents. It
  deletes the file unless you pass `-k` (step 7).
- The systemd unit runs with `ProtectHome=read-only` (it was `yes`) so the
  script can read `/home/deploybot/.env`. On a VM installed before this
  change, re-run `sudo ./install.sh` (step 6) to install the new unit and
  script; until then every run fails with `secrets file not readable`.
- To back up a different file, set `ENV_FILE=` in
  `/etc/quickdelivery-backup/backup.env`.

Because the backups hold every production secret, a leaked age private key
means a leaked `.env`: follow "If the age private key may have leaked" below.

### Service photos volume (PROD-PHOTO-STORAGE)

`saas_platform_service_photos_data` is a **required** volume: a run fails with
`required volume saas_platform_service_photos_data does not exist` when it is
missing. The volume is created by the first deploy whose compose file mounts it
(`docker compose up -d`). So, for the release that adds it:

1. Deploy the release first, then check the volume exists:
   `docker volume inspect saas_platform_service_photos_data`.
2. Only then update the backup on the VM (step 6: `scp` the backup directory
   again and re-run `sudo ~/quickdelivery-backup/install.sh`, which also runs
   one backup now).
3. Check that run logged an `ok: saas_platform_service_photos_data-<stamp>.tar.gz.age`
   line (`journalctl -u quickdelivery-backup.service --since -1h`).

If you install the new backup.sh before the deploy, the nightly run fails
until the deploy has happened; to skip the volume temporarily, set
`VOLUMES=saas_platform_documents_data saas_platform_attachments_data saas_platform_weft_chat_data`
in `/etc/quickdelivery-backup/backup.env`, and remove that line after the deploy.

### Chat attachments volume (BACKUP-WEFT-CHAT)

Production chat is the weft port, which keeps its attachments in
`saas_platform_weft_chat_data`. Until BACKUP-WEFT-CHAT the default volume list
did not include it, so **runs made by an older backup.sh hold no chat
attachments**. `restore.sh` still restores those runs and prints
`WARNING: <stamp> has no backup of volume saas_platform_weft_chat_data`.

Merging the change does not update the VM. To put it into effect:

1. Check the volume exists: `docker volume inspect saas_platform_weft_chat_data`.
   It is a **required** volume, so a run fails without it.
2. Check that no override hides it: `sudo grep -n VOLUMES /etc/quickdelivery-backup/backup.env`.
   A `VOLUMES=` line there replaces the whole default list: remove it. No such
   file, or no such line, is fine.
3. Update the backup on the VM (step 6), which also runs one backup now.
4. Check that run logged an `ok: saas_platform_weft_chat_data-<stamp>.tar.gz.age` line
   (`journalctl -u quickdelivery-backup.service --since -1h`).

`scripts/test_backup_volumes.sh` fails CI when a production volume is neither
backed up nor listed there as deliberately left out.

### What is NOT in the backup

- The age private key itself (by design: keep it offline, step 1).
- Redis (cache-like data with TTLs, by decision). It also holds the list of
  revoked tokens, so an empty Redis next to a restored MongoDB signs everyone out
  on purpose ([revocation marker](../DEPLOYMENT.md#revocation-marker-in-redis-jwtstore_generation)).
  Services from before REVOKE-GEN do not: there, revoked tokens work again.
- The mTLS certs in the deploy dir's `certs/` (regenerable) and `caddy_config`.
- Point-in-time consistency: a standalone mongod has no oplog, so writes made
  during the few seconds of the dump can land in some collections and not
  others. At 03:30 traffic is lowest, and this is acceptable at this scale.

### Cost (estimate, check the Azure pricing calculator)

Storage is per GB per month, about 2 US cents for Hot LRS and less for Cool.
30 daily runs of 50 MB come to 1.5 GB, i.e. a few cents per month. About 150
PUTs per month cost a fraction of a cent. Moving blobs to Cool at day 7 and
deleting them at day 30 triggers Cool's pro-rated 30-day early-deletion charge
for the remaining 7 days. At these sizes that is a fraction of a cent. If you
prefer, drop the Cool action and only delete.

## One-time setup

Do steps 1–6 once, in order. Step 7 verifies the whole chain.

### Step 1: age key pair, OFFLINE on your machine

```bash
age-keygen -o quickdelivery-backup-key.txt
```

(`age` is in the Fedora/Ubuntu/Homebrew repos as `age`; Windows: the release
binaries from the age GitHub project.) The command prints
`Public key: age1…`.

- Store `quickdelivery-backup-key.txt` (the line `AGE-SECRET-KEY-1…`) in **two**
  offline places, e.g. your password manager and an encrypted USB stick. If it is
  lost, every backup is unreadable. Optional: protect the file with a passphrase
  (`age -p -o quickdelivery-backup-key.txt.age quickdelivery-backup-key.txt`, then
  delete the plain file). `age -d -i quickdelivery-backup-key.txt.age` asks for
  the passphrase, and `restore.sh -i` accepts the same file.
- Replace the comment block in
  `infrastructure/deploy/backup/backup-recipient.pub` with the single public-key
  line `age1…` (you may keep `#` comment lines above it), and commit and push it
  the normal way. A second recipient line (a second key kept elsewhere) is
  allowed: either private key can then decrypt.
- Never copy the private key to the VM, into the repo, or into CI.

### Step 2: storage account and container (Azure Portal)

1. Portal → **Storage accounts** → **Create**.
   - Resource group: `quickdelivery-rg`. Name: e.g. `qdbackups<something>` (3–24
     lowercase letters/digits, globally unique). Region: the VM's region.
   - Performance **Standard**. Redundancy **LRS** (cheapest; GRS if you want a
     second region).
   - **Advanced**: *Require secure transfer* **on**; *Allow enabling anonymous
     access on individual containers* **off**; *Enable storage account key
     access* **on** (the SAS in step 3 is signed with the account key); *Minimum
     TLS version* **1.2**; *Default access tier* **Hot**.
   - **Data protection**: leave the defaults.
   - **Review + create** → **Create**.
2. The new account → **Data storage → Containers** → **+ Container**: name
   `backups`, *Anonymous access level* **Private** → **Create**.

### Step 3: the create/write-only SAS

Use a stored access policy: you can revoke or extend the SAS later without
rotating the account keys.

1. Container `backups` → **Settings → Access policy** → *Stored access
   policies* → **+ Add policy**: Identifier `backup-writer`, Permissions
   **Create** and **Write** only (NOT Read, List, Delete, Add, …), Start time:
   now, Expiry time: 1 year from now (write the date in your calendar a month
   before it) → **OK** → **Save**.
2. Container `backups` → **Settings → Shared access tokens**:
   - *Signing method*: **Account key**.
   - *Stored access policy*: **backup-writer**. The permissions and expiry then
     come from the policy and are greyed out. Without a policy, tick only
     **Create** and **Write** and set an expiry of at most 1 year.
   - *Allowed IP addresses*: optional, the VM's public IP (a stolen SAS then
     works nowhere else).
   - *Allowed protocols*: **HTTPS only**.
   - **Generate SAS token and URL** → copy the **Blob SAS URL**. It looks like
     `https://<account>.blob.core.windows.net/backups?sv=…&si=backup-writer&sr=c&sig=…`.
     It is a secret: paste it only into the VM (step 6), never into chat, a
     ticket or the repo.

backup.sh refuses a SAS whose `sp=` contains anything other than `c` and `w`.
With a stored access policy (`si=`), the permissions are in the policy, so
check them there.

> [!TIP]
> Stricter: **Create** alone is enough to upload new blobs, and unlike **Write**
> it cannot overwrite an existing one. If the first backup works with a
> Create-only policy, keep it that way. The immutability policy in step 5 closes
> the same gap.

### Step 4: off-host retention (lifecycle management)

Storage account → **Data management → Lifecycle management** → **Add a rule**:

1. *Details*: Rule name `backups-retention`; *Rule scope* **Limit blobs with
   filters**; *Blob type* **Block blobs**; *Blob subtype* **Base blobs** → Next.
2. *Base blobs*: If **Last modified** more than **7** days ago → **Move to cool
   storage**. **+ Add conditions**: If **Last modified** more than **30** days
   ago → **Delete the blob**.
3. *Filter set*: Blob prefix `backups/` → **Add**.

The same rule in the **Code view** tab:

```json
{
  "rules": [
    {
      "enabled": true,
      "name": "backups-retention",
      "type": "Lifecycle",
      "definition": {
        "actions": {
          "baseBlob": {
            "tierToCool": { "daysAfterModificationGreaterThan": 7 },
            "delete": { "daysAfterModificationGreaterThan": 30 }
          }
        },
        "filters": { "blobTypes": ["blockBlob"], "prefixMatch": ["backups/"] }
      }
    }
  ]
}
```

Lifecycle rules run about once a day, so a blob can outlive day 30 by a day or two.

### Step 5 (optional, recommended): immutability

With a time-based retention policy, nobody can delete or overwrite a backup
before it expires, not even someone holding the account key.

Container `backups` → **Settings → Access policy** → *Immutable blob storage* →
**+ Add policy**: Policy type **Time-based retention**, Retention period **14**
days → **Save**.

- Keep it **unlocked** at first: an unlocked policy can still be changed or
  removed. **Locking it is irreversible**: it cannot be removed or shortened
  afterwards, and the container cannot be deleted while blobs are retained.
  Lock it only once the backups have run well for a few weeks.
- The retention period (14) must stay at or below the lifecycle delete age
  (30), otherwise the delete action keeps failing until retention ends.

### Step 6: install on the VM

From a checkout of this repo on your machine. `<you>@<vm>` is your SSH login to
the VM:

```bash
scp -r infrastructure/deploy/backup <you>@<vm>:quickdelivery-backup
```

On the VM:

```bash
sudo ~/quickdelivery-backup/install.sh --set-sas
```

Paste the Blob SAS URL from step 3. It is not echoed and not stored in your
shell history. Then:

```bash
sudo ~/quickdelivery-backup/install.sh
```

install.sh installs `age` with apt if it is missing, copies `backup.sh`, the
public key and the units, creates the directories with root-only modes,
enables the timer and runs one backup immediately, then prints its status. It
refuses to run while `backup-recipient.pub` is still the placeholder. Re-run it
after any change to the files (pull, then `scp` again): it is idempotent.

Optional overrides go in `/etc/quickdelivery-backup/backup.env` (root, mode
600), one `KEY=value` per line, e.g. `DUMP_MEMORY=256m`. The keys are listed at
the top of `backup.sh`.

### Step 7: test-restore the first backup on your machine

1. Portal → container `backups` → **Browse** → `<vm hostname>/` → the newest
   `<stamp>/` → download every file into one folder, e.g. `~/qd-restore/<stamp>/`.
2. From the repo checkout:

   ```bash
   infrastructure/deploy/backup/restore.sh -i quickdelivery-backup-key.txt ~/qd-restore/<stamp>
   ```

   It verifies `SHA256SUMS` and restores Mongo into a throwaway `mongo:7`
   container (no published ports, removed at the end). It prints one
   `<db>.<collection> <count>` line per collection, then extracts each volume
   into a temp dir, prints file counts and sizes, and deletes the temp dir. At
   the end it prints a volume count report, one
   `volume <name> <files> files <bytes> bytes` line per volume, and a
   `WARNING: <stamp> has no backup of volume <name>` line for each of
   documents, attachments, weft chat and service photos that is missing from the run
   (expected only for runs taken before that volume existed). For
   `env-<stamp>.age` it decrypts to a mode-600 temp file, prints its path, size
   and line count (compare them with `stat -c %s` and `wc -l` of
   `/home/deploybot/.env` on the VM), and deletes the file. `-k` keeps the container, the dirs and the secrets file; they contain
   personal data and production secrets, so delete them when done.
3. Compare with production. On the VM (read-only, prints the same format):

   ```bash
   sudo ~/quickdelivery-backup/restore.sh --counts saas-mongo
   ```

   The counts match exactly if nothing was written since the backup. Otherwise,
   collections that only grow (ledger, messages, notifications) are equal or
   slightly higher in production.
4. Delete the downloaded files when done (`rm -r ~/qd-restore`).

Repeat step 7 once a month: a backup that has never been restored is not a
backup.

## Daily operation

```bash
systemctl list-timers quickdelivery-backup.timer        # next / last run
systemctl status quickdelivery-backup.service           # last result
journalctl -u quickdelivery-backup.service --since -2d   # step log
sudo cat /var/lib/quickdelivery-backup/last-success      # UTC time of the last good run
sudo ls -l /var/backups/quickdelivery/                   # last 3 local runs
sudo systemctl start quickdelivery-backup.service        # run one now (blocks)
```

A healthy run logs `start run …`, one `ok:` line per artifact and upload,
`ok: kept …` and finally `BACKUP OK: run <stamp>, <size> encrypted, …`.

If `last-success` is older than about 26 hours, a run was missed or failed,
even if there is no FAILED marker (for example, the timer is disabled).

## When a backup fails

`systemctl status quickdelivery-backup.service` shows `failed` and a
`BACKUP FAILED: …` line. `/var/lib/quickdelivery-backup/FAILED` says which step
failed, and the next successful run removes it. The local copies of a failed
run stay in place: if only the upload failed, they are still good.

| Log line | Cause | Fix |
| :--- | :--- | :--- |
| `upload rejected: HTTP 403 <Code>AuthenticationFailed</Code>` | SAS expired, revoked, or mistyped | new SAS (step 3), `sudo install.sh --set-sas` |
| `upload rejected: HTTP 403 <Code>AuthorizationPermissionMismatch</Code>` | the policy lacks Create/Write | fix the stored access policy |
| `upload rejected: HTTP 403 <Code>AuthorizationSourceIPMismatch</Code>` | the VM's public IP changed | update *Allowed IP addresses*, new SAS |
| `upload rejected: HTTP 409 …` | a blob with that name already exists (should not happen: names carry the run's second-resolution stamp and runs never overlap) | rerun; if it repeats, look at the container in the Portal |
| `SAS expired at …` / `WARN: SAS expires in N days` | expiry near or past | extend the policy's expiry (step 3, same SAS keeps working) or make a new SAS |
| `mongodump sidecar exited 137` | the dump hit its memory cap | `DUMP_MEMORY=256m` in `backup.env` (the host has about 380 MB free) |
| `container saas-mongo is not running` | Mongo down | fix Mongo first; nothing to back up |
| `only N MB free under /var/backups/quickdelivery` | disk below 2 GB free | free disk (Docker images, logs); `MIN_FREE_MB` overrides |
| `another backup run holds …/.lock` | a manual run overlapped the timer | wait for it |
| `run killed or failed outside the script: result=oom-kill` | the unit hit `MemoryMax=128M` | look at the journal, raise `MemoryMax` in the unit |

### Failure alerts (later, not installed)

When you want a push notification, add an `OnFailure=` unit. Do not paste the
webhook URL into the repo. Example for a Discord webhook:

1. Put the webhook URL in a root-only file:

   ```bash
   sudo install -m 600 /dev/null /etc/quickdelivery-backup/discord-webhook
   sudo nano /etc/quickdelivery-backup/discord-webhook
   ```

2. `/usr/local/lib/quickdelivery-backup/alert.sh` (mode 755). The URL reaches
   curl through stdin, never through the command line:

   ```sh
   #!/bin/sh
   set -eu
   marker="$(head -c 300 /var/lib/quickdelivery-backup/FAILED 2>/dev/null || echo 'no marker; see journalctl -u quickdelivery-backup')"
   msg="$(printf 'Backup FAILED on %s: %s' "$(hostname -s)" "$marker" | tr -d '"\\\n')"
   printf 'url = "%s"\n' "$(cat /etc/quickdelivery-backup/discord-webhook)" |
     curl -sS --fail -K - -H 'Content-Type: application/json' -d "{\"content\": \"$msg\"}"
   ```

3. `/etc/systemd/system/quickdelivery-backup-alert.service`:

   ```ini
   [Unit]
   Description=Alert: QuickDelivery backup failed

   [Service]
   Type=oneshot
   ExecStart=/usr/local/lib/quickdelivery-backup/alert.sh
   ```

4. In `/etc/systemd/system/quickdelivery-backup.service`, uncomment
   `OnFailure=quickdelivery-backup-alert.service`, then
   `sudo systemctl daemon-reload`. Test it with
   `sudo systemctl start quickdelivery-backup-alert.service`.

For email, use the same pattern with an SMTP relay CLI (e.g. `msmtp`).

### Dead-man ping (OBS-MIN)

backup.sh pings a [healthchecks.io](https://healthchecks.io) check: `…/start`
when a run gets going, the bare URL when it finishes and `…/fail` when it
fails. If the pings stop (VM dead, timer dead, backup hanging), the check goes
red and healthchecks.io alerts you at the daily expiry (period 1 day, grace
2 h) — including for failures *outside* backup.sh: an install that never runs,
an OOM-killed run, MongoDB down before `mongodump`. A successful backup is
your proof-of-life; a silent backup is a lost backup.

- The ping URL is a secret. paste it with `sudo install.sh --set-ping` into
  `/etc/quickdelivery-backup/ping` (root, mode 600; never into the repo or a
  chat). Every ping is best effort: a missing or empty file only logs
  `ping: dead-man ping disabled …`, and an unreachable ping endpoint is a
  WARN that never fails or meaningfully delays the backup.
- To disable the feature again, delete the ping file: `sudo rm
  /etc/quickdelivery-backup/ping`.
- Account and check creation, and how to test the alert, are in
  [MONITORING.md](MONITORING.md).

## Renewing the SAS, rotating the key

- **SAS**: backup.sh warns 30 days before expiry. With a stored access policy,
  extend the policy's *Expiry time* (step 3.1): the existing SAS keeps working.
  To revoke a leaked SAS, delete the policy (it stops working at once), then
  create a new policy and SAS and run `sudo install.sh --set-sas`.
- **age key**: generate a new pair (step 1) and put the new public key in
  `backup-recipient.pub`, then re-run `install.sh`. Keep the OLD private key
  until the last backup encrypted to it has aged out (30 days). If the old key
  may have leaked, follow the section below instead.

### If the age private key may have leaked

The backups contain the whole `.env`, so treat every production secret as
leaked, not just the data:

1. **Rotate every secret in `/home/deploybot/.env`**: `JWT_SECRET`,
   `JWT_SIGNING_KEYS` (with `JWT_PUBLIC_KEYS`), `DOCUMENT_SIGNING_SECRET`,
   `RESEND_API_KEY`, `FCM_SERVICE_ACCOUNT_JSON_B64`, `GOOGLE_MAPS_SERVER_KEY`, `OTP_AES_KEY`, `INTERNAL_SERVICE_TOKEN`, `ADMIN_API_TOKEN`, the Mongo root
   password and the Redis password, plus any other credential in the file.
   Then redeploy.
2. **Re-encrypt the documents and photos with a new
   `DOCUMENT_ENCRYPTION_KEY`**: see "Changing `DOCUMENT_ENCRYPTION_KEY`" below.
3. **Make a new age key pair** (step 1), put the new public key in
   `backup-recipient.pub`, and re-run `install.sh`. Delete the old blobs where
   you can (this is impossible during an immutability period).
4. Update the password-manager copy of `.env`.

### Changing `DOCUMENT_ENCRYPTION_KEY`

`services/auth-service/cmd/encrypt-documents` re-encrypts a directory from the
old key to the new one. It checks every file first. If one opens with neither
key, it lists the file and changes nothing. It can be run again after an
interruption.

> [!CAUTION]
> **Chat attachments are not covered.** The production chat-service is the weft
> port. It stores attachments in `saas_platform_weft_chat_data` in its own
> format, which this tool does not read, and compose gives it the same
> `DOCUMENT_ENCRYPTION_KEY`. Before changing the key, either give chat its own
> variable in `docker-compose.prod.yml` that keeps the old key, or re-encrypt
> its volume with a weft tool. Otherwise existing chat attachments stop opening.

1. On the laptop, build the tool and copy it to the VM:

   ```bash
   CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o encrypt-documents ./services/auth-service/cmd/encrypt-documents
   scp encrypt-documents <you>@<vm>:
   ```

2. On the VM, take a fresh backup, then stop auth-service and user-service.
3. In a root shell (`sudo -i`), read both keys without echoing them, then do a
   dry run. The keys go in the environment, never on the command line:

   ```bash
   read -rs DOCUMENT_ENCRYPTION_KEY_OLD; read -rs DOCUMENT_ENCRYPTION_KEY
   export DOCUMENT_ENCRYPTION_KEY_OLD DOCUMENT_ENCRYPTION_KEY
   for v in documents service_photos attachments; do
     /home/<you>/encrypt-documents -dry-run -dir "$(docker volume inspect -f '{{.Mountpoint}}' saas_platform_${v}_data)" || break
   done
   ```

   (`attachments` is the old chat-service's volume, kept for a rollback.)
4. If all three dry runs succeed, repeat the loop without `-dry-run`.
5. Put the new key in `.env`, start the services, and open one document and one
   service photo. Then take another backup, and keep the old key until the last
   backup made with it has aged out.

## Restore into production (DANGEROUS)

> [!CAUTION]
> This overwrites live data. Do it only after a test restore (step 7) of the
> same files succeeded, during announced downtime, and step by step. The
> private key stays on your machine: you decrypt locally and copy plaintext to
> the VM only for the duration of the restore.

`<stamp>` is the run to restore, `<you>@<vm>` your SSH login. Run the VM
commands in a root shell (`sudo -i`).

1. **Pre-restore dump (mandatory).** Take a backup of the current state first,
   even if it is broken. You may need it to undo the restore:

   ```bash
   systemctl start quickdelivery-backup.service && systemctl status quickdelivery-backup.service
   ```

   Note the new `<stamp>` it prints. If it cannot run (e.g. Mongo does not
   start), stop Mongo and take a raw copy of its volume instead:

   ```bash
   docker stop saas-mongo
   docker run --rm -v saas_platform_mongo_data:/src:ro --entrypoint tar mongo:7 -C /src -czf - . > /var/backups/quickdelivery/pre-restore-mongo_data-$(date -u +%Y%m%dT%H%M%SZ).tar.gz
   docker start saas-mongo
   ```

2. **Decrypt on your machine** and copy the plaintext to the VM:

   ```bash
   age -d -i quickdelivery-backup-key.txt -o mongo.archive.gz ~/qd-restore/<stamp>/mongo-<stamp>.archive.gz.age
   scp mongo.archive.gz <you>@<vm>:/tmp/
   ```

   (Same for a volume: `…-<stamp>.tar.gz.age` → `<volume>.tar.gz`. If the
   VM was rebuilt and `.env` is lost: `age -d -i quickdelivery-backup-key.txt
   -o env ~/qd-restore/<stamp>/env-<stamp>.age`, copy it to
   `/home/deploybot/.env` with owner `deploybot` and mode 600, and delete the
   local plaintext.)

3. **Stop the app containers** (Mongo keeps running; Caddy stays up and returns
   errors meanwhile):

   ```bash
   docker stop saas-api-gateway saas-auth-service saas-chat-service saas-user-service saas-notification-service saas-kyc-reviewer-console
   ```

4. **Mongo.** `--drop` replaces each collection contained in the archive. It
   leaves collections that are not in the archive untouched. To restore just
   one database, add `--nsInclude 'auth_db.*'`. This uses the same
   memory-capped sidecar as the backup, and the password goes in through stdin:

   ```bash
   install -d -m 700 /var/backups/quickdelivery/restore
   mv /tmp/mongo.archive.gz /var/backups/quickdelivery/restore/
   u="$(docker exec saas-mongo printenv MONGO_INITDB_ROOT_USERNAME)"
   p="$(docker exec saas-mongo printenv MONGO_INITDB_ROOT_PASSWORD)"
   printf "password: '%s'\n" "${p//\'/\'\'}" | docker run -i --rm --network container:saas-mongo --memory 256m \
     --tmpfs /run/qdb:size=64k,mode=0700 -v /var/backups/quickdelivery/restore/mongo.archive.gz:/in.archive.gz:ro \
     --entrypoint sh mongo:7 -c 'umask 077; cat >/run/qdb/cfg && exec mongorestore --config /run/qdb/cfg --username "$1" --authenticationDatabase admin --host 127.0.0.1 --port 27017 --archive=/in.archive.gz --gzip --drop --numParallelCollections=1' sh "$u"
   unset p
   ~/quickdelivery-backup/restore.sh --counts saas-mongo
   ```

   Compare the counts with the ones restore.sh printed in the test restore.
   The archive also holds the admin users and roles from backup time, and
   mongorestore restores them (its log says `restoring users from archive`).
   If you changed the Mongo root password after that backup, check in step 6
   that the services can still log in.
   If the services have their own Mongo users (`mongo-users.sh status`), run
   `mongo-users.sh create` now: it gives the users the passwords that `.env`
   has, whatever the archive held ([MONGO-USERS.md](MONGO-USERS.md)).

5. **Volumes** (only if they are lost or damaged). Extraction adds and
   overwrites files and keeps files that are not in the archive. It keeps the
   archived owners and modes:

   ```bash
   mv /tmp/saas_platform_documents_data.tar.gz /var/backups/quickdelivery/restore/
   docker run --rm --network none -v saas_platform_documents_data:/dst \
     -v /var/backups/quickdelivery/restore/saas_platform_documents_data.tar.gz:/in.tar.gz:ro \
     --entrypoint tar mongo:7 -C /dst -xzf /in.tar.gz
   ```

   Same for `saas_platform_attachments_data`. For
   `saas_platform_weft_chat_data` add `--numeric-owner` as in the next command:
   its files belong to uid and gid 65532 (the weft image's `nonroot`), and chat
   cannot read them under another owner. For
   `saas_platform_service_photos_data` add `--numeric-owner`, so the files stay
   owned by the user-service `appuser` (uid 100, gid 101) whatever names the
   tar image knows, then check the owner:

   ```bash
   mv /tmp/saas_platform_service_photos_data.tar.gz /var/backups/quickdelivery/restore/
   docker run --rm --network none -v saas_platform_service_photos_data:/dst \
     -v /var/backups/quickdelivery/restore/saas_platform_service_photos_data.tar.gz:/in.tar.gz:ro \
     --entrypoint tar mongo:7 --numeric-owner -C /dst -xzf /in.tar.gz
   docker run --rm --network none -v saas_platform_service_photos_data:/p:ro --entrypoint ls mongo:7 -lnd /p /p/services
   ```

   (`/p/services` exists once any photo was uploaded.) Both lines must show
   `100 101` (the `uid gid` that
   `docker exec saas-user-service id` prints after step 6). The files are only
   readable with the production `DOCUMENT_ENCRYPTION_KEY` from the time they
   were written.

6. **Start the app** and check it:

   ```bash
   docker start saas-auth-service saas-user-service saas-chat-service saas-notification-service saas-api-gateway saas-kyc-reviewer-console
   docker ps --format '{{.Names}} {{.Status}}'
   ```

7. **Delete the plaintext** on both sides:

   ```bash
   rm -rf /var/backups/quickdelivery/restore         # on the VM
   rm -f mongo.archive.gz *.tar.gz                   # on your machine, in the folder you used
   ```

To undo, restore the pre-restore dump from step 1 the same way.
