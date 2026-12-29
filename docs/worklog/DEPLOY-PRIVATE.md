# Worklog: DEPLOY-PRIVATE — GitLab check for a private saas-core-deploy

## Task and scope
- Task ID: DEPLOY-PRIVATE
- Item IDs covered: issue #13 (making `saas-core-deploy` private)
- Allowed paths: `scripts/continuity/gitlab-ci.sh`, `scripts/test_continuity.sh`,
  `docs/runbooks/GITHUB-DOWN.md`, this file
- Branch: claude/project-thread-nnsgme, created from logic-exploitation

## Decisions taken
- `gitlab-ci.sh` asked the public GitHub API, without signing in, whether GitHub had
  deployed the commit. On a private repository that never gets an answer, so every
  release would use the full pipeline (about 35 of 400 minutes a month). It now sends
  the read-only token from the GitLab CI variable `DEPLOY_STATUS_TOKEN`.
- No token, an expired token or no answer still means "not deployed": the full pipeline
  runs, as before.

## Changes per commit (message only — NO SHAs)
1. `ci(DEPLOY-PRIVATE): ask GitHub about the deploy with a read-only token`

## Verification
- `bash scripts/test_continuity.sh` — all continuity tests passed, including the new
  "without the read token it tests"
- `make check` — PASS

## Unverified
- The request against the real private repository from a GitLab job: it needs the
  repository to be private and the owner to create the token.

## Follow-ups / out-of-lane findings
- The owner creates `DEPLOY_STATUS_TOKEN` (step 3 of the runbook's one-time setup).

## Open questions
- none
