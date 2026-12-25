# Worklog: PAY-BYPASS-ENV — test payment bypass only in local/test

## Task and scope
- Task ID: PAY-BYPASS-ENV
- Item IDs covered: GitHub issue #53 (KEY-FAILFAST follow-up)
- Allowed paths (lane suggested in the issue): `services/user-service/internal/config/**`, `docs/worklog/PAY-BYPASS-ENV.md`
- Agent branch: `claude/pay-bypass-env` (cloud session, opened as a pull request), created from logic-exploitation

## Decisions taken
- `config.Load` refuses `ALLOW_TEST_PAYMENT_BYPASS=true` unless `isDevOnlyAppEnv(APP_ENV)` is true: `local` or
  `test`, trimmed and case-insensitive. An unset `APP_ENV` still means production.
- The runtime checks in the handlers (exact `local` / `test`) are unchanged. They are stricter than the config
  check, so `APP_ENV=LOCAL` starts but keeps the bypass off.

## Changes per commit (message only — NO SHAs)
1. `fix(PAY-BYPASS-ENV): refuse the test payment bypass outside local/test`

## Verification
- `TestLoad_AllowTestPaymentBypass` on the old code: fails for `Production`, ` production `, `prod`, `staging`
  and `development`. With the fix: passes.
- `make check` — required by `make commit`; see the pull request for where it ran.

## Unverified
- `tests/e2e` was not run locally. Its stack uses `APP_ENV=local` from
  `infrastructure/staging/.env.staging.example`, which still accepts the flag.

## Follow-ups / out-of-lane findings
- `infrastructure/staging/docker-compose.staging.yml` defaults the flag to `true`. A staging env file with
  `APP_ENV` other than local/test must now set `ALLOW_TEST_PAYMENT_BYPASS=false`, or user-service refuses to start.
- `infrastructure/.env.example` (hot path, not edited) still says "refused when APP_ENV=production".
- For the owner's docs fold: `AI_CONTEXT.md` describes the old check under "Deferred by decision" (Payments) and
  lists this gap under "Known open items".

## Open questions
- none
