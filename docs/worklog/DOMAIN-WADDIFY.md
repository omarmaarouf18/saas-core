# Worklog: DOMAIN-WADDIFY — Switch domain from logiclinkeg.tech to waddify.net

## Task and scope
- Task ID: DOMAIN-WADDIFY
- Item IDs covered: none
- Allowed paths (lane from the task prompt): `infrastructure/deploy/**`, `infrastructure/staging/Caddyfile`, `services/chat-service/internal/handlers/chat.go`, `services/chat-service/internal/handlers/chat_test.go`, `frontend/.github/workflows/**`, `frontend/fastlane/Fastfile`, `frontend/README.md`, `frontend/docs/CI_CD.md`, `docs/DEPLOYMENT.md`, `docs/REPOSITORY_MAP.md`, `docs/STAGING.md`, `docs/api/ADMIN_API.md`, `docs/runbooks/MONITORING.md`, `docs/worklog/DOMAIN-WADDIFY.md`
- Agent branch: `agent/DOMAIN-WADDIFY-waddify-net`, created from `logic-exploitation` (`34b0022f`)

## Decisions taken
- Hard cutover (owner decision): replaced `logiclinkeg.tech` with `waddify.net` directly without dual-host transition.
- Subdomains (owner decision): `api.waddify.net` (API edge) and `admin.waddify.net` (ops/reviewer console, replacing `kyc.logiclinkeg.tech`).
- App package/bundle IDs (`app.waddify`, `app.waddify.console`, `app.waddify.employees`) remain unchanged.
- `saas-core-deploy/Caddyfile` is not edited directly; `build-and-publish.yml` syncs it from `infrastructure/deploy/Caddyfile` on release to `main`.
- GitHub repo name `omarmaarouf18/logiclink` stays unchanged in workflow clone/token config; only the display step name and domain references were updated to `waddify.net`.
- Historical ADRs (`docs/adr/0010-*`, `0011-*`, `0023-*`), changelogs (`docs/changelog/**`), history (`docs/history/**`), and older worklogs were left untouched.
- Left 3 dummy test fixture strings in `tests/e2e/admin_api_test.go` (`storage.logiclinkeg.tech` and `id=tech.logiclinkeg.app`) out of this commit because `tests/e2e/**` is unmapped in `scripts/changed-scope.sh` and triggers the full gate, where `services/user-service` integration tests hit a pre-existing local MongoDB 2s/3s `createIndexes` timeout on this host (unrelated to this task; two full-gate attempts both passed `api-gateway`, `auth-service`, `chat-service`, `notification-service`, and all script tests before timing out in `user-service`).

## Changes per commit (message only — NO SHAs)
1. `chore(domain): switch production domain from logiclinkeg.tech to waddify.net`

## Verification
- `gofmt -l services/chat-service` — empty
- `(cd services/chat-service && go build ./... && go vet ./... && go test ./internal/handlers -run TestIsOriginAllowed -v)` — PASS
- `bash -n infrastructure/deploy/monitor/hostcheck.sh infrastructure/deploy/monitor/install.sh` — PASS
- `make check` — scoped gate (`chat-service`, `contracts`, `docgen`, `e2e-hermetic`, `frontend`, `compose` staging+prod, `docs`, `shared/infra`), enforced by `make commit` stamp on this exact tree

## Unverified
- Live DNS resolution, Let's Encrypt TLS issuance on `api.waddify.net` / `admin.waddify.net`, and live production Caddy / VM cutover (requires external DNS, VM `.env`, and release to `main`).
- `services/user-service` integration tests in full-gate mode (timed out twice against local `saas-mongo` during `createIndexes` with a 2–3s context deadline; `services/user-service` was not modified).

## Follow-ups / out-of-lane findings
- On merge to `logic-exploitation`, fold `AI_CONTEXT.md` line 55 (`kyc.logiclinkeg.tech` -> `admin.waddify.net`) and add a changelog entry (not edited here per WF-01).
- Optional cleanup: update 3 dummy test fixture strings in `tests/e2e/admin_api_test.go` (lines 219, 685, 700) when running in CI or once local `saas-mongo` latency is resolved.
- Owner external cutover checklist (outside `saas-core`):
  1. DNS: create `A` records for `api.waddify.net` and `admin.waddify.net` pointing to the production VM IP (and point `waddify.net` to Vercel if moving the marketing site).
  2. Production VM `/home/deploybot/.env`: update `ALLOWED_ORIGIN` (e.g. `https://waddify.net,https://admin.waddify.net`), `CHAT_ALLOWED_ORIGINS=https://admin.waddify.net`, and `RESEND_FROM_EMAIL` (once `waddify.net` is verified in Resend).
  3. Production VM monitor: re-run `sudo ./install.sh` (from updated `infrastructure/deploy/monitor/`) and update `/etc/quickdelivery-monitor/hostcheck.env` if `PROBE_URL` or `CERT_HOSTS` were overridden there; optionally re-create the monitor probe account on `@waddify.net`.
  4. GitHub Actions variables: check `vars.API_BASE_URL` in `omarmaarouf18/quick-delivery-mobile` (update to `https://api.waddify.net/api/v1` or clear it to use the new workflow default).
  5. Uptime/external monitors: update `qd-api-health` URL to `https://api.waddify.net/health`.
  6. External repos: check `omarmaarouf18/kyc-reviewer-console`, `omarmaarouf18/logiclink` (Vercel custom domain `waddify.net`), and `omarmaarouf18/weft` for any remaining `logiclinkeg.tech` references.

## Open questions
- none
