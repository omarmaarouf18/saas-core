# Worklog: MD-SHA-IGNORED — the commit hash check leaves ignored files alone

## Task and scope
- Task ID: MD-SHA-IGNORED
- Item IDs covered: none
- Allowed paths (lane from the task prompt): `scripts/check-md-shas.sh`, `scripts/test_check_md_shas.sh`, `.githooks/pre-push`, `.github/workflows/ci.yml`, `docs/CI_CD_AND_HOOKS.md`, this file. The owner approved the change to the hook and CI.
- Agent branch: `agent/MD-SHA-IGNORED-skip-ignored-files`

## Decisions taken
- The check read every `*.md` on disk, so third-party documents in an ignored build folder (`frontend/build/ios-linux-sim`) blocked a push. It now asks git: tracked files, and new files that are not ignored.
- One script for the hook and CI, instead of two copies of the loop.
- Stricter than before: a name with a space used to be skipped without a message, and `vendor/` and `node_modules/` are no longer excluded when their files are tracked (none are today). When git itself fails, the check fails.

## Changes per commit (message only — NO SHAs)
- fix(gate): the commit hash check leaves ignored files alone

## Verification
- `scripts/test_check_md_shas.sh`: made-up and unreachable hashes block in tracked files, new files, names with spaces and tracked files of an ignored folder; an ignored file passes.
- The script on this repository, `shellcheck`, full `make check`.

## Unverified
- The changed CI step runs on GitHub only after the push.

## Follow-ups / out-of-lane findings
- none

## Open questions
- none
