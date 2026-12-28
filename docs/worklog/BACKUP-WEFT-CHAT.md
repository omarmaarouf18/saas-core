# Worklog: BACKUP-WEFT-CHAT — chat attachments in the daily backup

## Task and scope
- Task ID: BACKUP-WEFT-CHAT
- Item IDs covered: none (finding of the 2026-12-26 code audit, plus two small findings of the docs review)
- Allowed paths: `infrastructure/deploy/backup/**`, `infrastructure/deploy/deploy.yml`,
  `docs/runbooks/BACKUP-RESTORE.md`, `frontend/.github/workflows/build-apk.yml`,
  `frontend/docs/CI_CD.md`, `scripts/test_*.sh`. Ownership of `infrastructure/**` was requested
  from the owner together with the push.
- Agent branch: claude/project-thread-ebsozx, created from logic-exploitation

## Decisions taken
- `saas_platform_weft_chat_data` is a required volume, like the others: a missing volume fails the
  run loudly instead of being skipped with a warning.
- `saas_platform_attachments_data` stays in the backup: it holds the old chat-service's files for a rollback.
- A `VOLUMES=` line in the VM's `backup.env` still replaces the default list; the runbook says to check for one.
- `scripts/test_backup_volumes.sh` compares the production compose file with both scripts, so a new
  volume cannot be forgotten silently. Deliberately not backed up: Mongo's raw volume (dumped
  instead), Redis, `caddy_config`.

## Changes per commit (message only — NO SHAs)
1. `fix(BACKUP-WEFT-CHAT): back up the chat attachments volume`
2. `fix(BACKUP-WEFT-CHAT): generate the reviewer console certificate on a fresh VM`
3. `fix(BACKUP-WEFT-CHAT): point the per-ABI APK links at files that exist`

## Verification
- `infrastructure/deploy/backup/test/e2e-local.sh` — PASS (four volumes, and a run without the chat volume still restores)
- `scripts/test_backup_volumes.sh` — PASS; FAIL as intended against the previous backup.sh and restore.sh
- `scripts/test_apk_channel.sh` — PASS; FAIL as intended against the previous build-apk.yml
- The certificate step of deploy.yml, run in an empty directory: the reviewer-console certificate verifies against the CA

## Unverified
- A restore of a production run that holds the chat volume.

## Checked on the VM later (2026-12-26, reported by the backup thread)
- `backup.env` did not exist, and the installed backup.sh lacked the chat volume. After `install.sh`, the 17:50 UTC
  run backed up and uploaded `saas_platform_weft_chat_data`.

## Follow-ups / out-of-lane findings
- The certificate step of deploy.yml leaves the generated private keys at mode 600, which the
  containers' users cannot read (`docs/DEPLOYMENT.md` step 5.3 asks for 644). It only matters on a
  VM with no certificates. The continuity deploy uses `generate-certs.sh`, which sets 644.

## Open questions
- none
