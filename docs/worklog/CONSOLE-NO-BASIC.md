# Worklog: CONSOLE-NO-BASIC — The shared console password comes off

## Task and scope
- Task ID: CONSOLE-NO-BASIC
- Item IDs covered: none (follow-up of issue #125)
- Allowed paths (lane from the task prompt): `infrastructure/deploy/Caddyfile`, `infrastructure/deploy/docker-compose.prod.yml`, `infrastructure/.env.example`, `docs/**` except the shared docs. The owner asked for this change on the edge.
- Agent branch: agent/CONSOLE-NO-BASIC-remove-shared-console-password, created from logic-exploitation

## Decisions taken
- Owner, 2026-12-30: the old shared username and password in front of `kyc.logiclinkeg.tech` go away. The console's own sign-in stays.
- A change of its own, released after CONSOLE-CODE-ONLY is live. Before that, one stolen token from before sign-in codes would be enough to get in.

## Changes per commit (message only — NO SHAs)
1. `feat(edge): take the shared password off the console`

## Verification
- `make check` — PASS
- `caddy validate` with the production Caddy image — valid
- The new site block in the production Caddy image in front of a stand-in console: 200 without a password, with the three security headers — PASS

## Unverified
- The production site itself, which needs the release

## Follow-ups / out-of-lane findings
- `AI_CONTEXT.md` still says that `basic_auth` stays; the owner's fold corrects it.
- After the release, the two `KYC_CONSOLE_BASIC_AUTH_*` lines in `/home/deploybot/.env` do nothing. Keep them while a rollback to the older Caddyfile is possible.

## Open questions
- none
