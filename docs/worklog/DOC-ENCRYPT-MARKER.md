# Worklog: DOC-ENCRYPT-MARKER — encrypted documents name their key

## Task and scope
- Task ID: DOC-ENCRYPT-MARKER
- Item IDs covered: GitHub issue #20
- Paths touched: `shared/infra/storage/**` (hot path: the format lives there, so the issue cannot be fixed
  without it), `services/auth-service/cmd/encrypt-documents/**`, one comment in
  `services/chat-service/internal/handlers/storage_unavailable_test.go`, `docs/DEPLOYMENT.md`,
  `docs/runbooks/BACKUP-RESTORE.md`
- Branch: `claude/doc-encrypt-marker`, created from `logic-exploitation` after PR #65

## Decisions taken
- New files start with a 16-byte header: magic, version, key id. The header is authenticated. The key id is a
  truncated SHA-256 of the key.
- Old files (no header) stay readable, and are not rewritten unless the key changes.
- `encrypt-documents` takes the previous key from `DOCUMENT_ENCRYPTION_KEY_OLD` (environment only) and
  re-encrypts from it. There is no command-line flag for it, so it stays out of the process list.
- An old file under an unknown key looks like random bytes. The tool therefore treats a file as plaintext only
  if it is a JPEG, PNG or PDF, the types the services accept. Anything else stops the run before any write.
- Files are replaced atomically and keep their owner and mode.
- The services read with one key only, so a key change needs them stopped.

## Changes per commit (message only — NO SHAs)
1. `fix(DOC-ENCRYPT-MARKER): mark encrypted documents with their key and add a key change path`

## Verification
- See the pull request for the commands and results.

## Unverified
- The runbook commands were not run on the production VM. The tool was run on test directories only.

## Follow-ups / out-of-lane findings
- The production chat-service is the weft port. It shares `DOCUMENT_ENCRYPTION_KEY` but stores attachments in
  its own format, so a key change also needs a separate chat key or a weft re-encryption tool. The runbook
  says so.
- `AI_CONTEXT.md` lists this problem under "Known open items": remove the `encrypt-documents` line when folding.

## Open questions
- none
