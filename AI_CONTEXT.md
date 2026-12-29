# AI Context: Quick Delivery

Current state of the repository for an agent starting work today. Keep it short: history goes to
[docs/changelog/](docs/changelog/) and [docs/history/](docs/history/), not here.

## Project summary

Quick Delivery is a multi-tenant SaaS marketplace: customers book delivery, ride (backend category
`transport`) and shipping services offered by tenant owners, whose employees (couriers/drivers) carry out
the jobs. It has real-time chat, live location tracking, escrow/wallet accounting, subscriptions, KYC and
support tickets. Users see the brand name Waddify (ADR-0029). The backend is Go microservices on Docker
Compose with MongoDB and Redis. The client is one Flutter codebase that builds three apps (ADR-0030). The repo is called `saas-core` internally.

## Repo layout

| Path | What it is |
| :--- | :--- |
| `services/` | Five Go microservices (one module each): api-gateway, auth, chat, notification, user. |
| `shared/infra/` | Shared Go library, compile-time only: resilience, ratelimit, tlsutil, jwtutil, passwordpolicy, redact, reviewerauth, storage, handlerutil, docgen (docs drift tests). |
| `frontend/` | Flutter client for all roles (customer, owner, employee). EN plus Egyptian Arabic (`ar_EG`). |
| `infrastructure/` | Compose stacks: local `docker-compose.yml`, `staging/`, `deploy/` (prod), plus mTLS `certs/`. |
| `tests/` | Cross-service Go suites: `contracts/` (inter-service contracts), `e2e/` (staging contract + journey tests). |
| `tools/` | `docgen` (generates the APPLICATION_MAP endpoint table), `paritycheck`, and pinned CI tool versions (`versions.env`). |
| `scripts/` | Staging up/down, release, gate and frontend audit scripts. `continuity/` deploys without GitHub. |
| `docs/` | ADRs, changelogs, runbooks, frontend docs. Index: [docs/README.md](docs/README.md). |

The reviewer/ops console lives in a separate repo (`kyc-reviewer-console`). The deploy and mobile-release
repos are described in [docs/REPOSITORY_MAP.md](docs/REPOSITORY_MAP.md).

## Workflow

Branches, commits, pushes, hooks and reporting rules: see `docs/WORKFLOW.md` and `CLAUDE.md`.
They are not repeated here.

## Architecture

All client traffic goes through api-gateway, which reverse-proxies to the services. Ports are the
defaults from `infrastructure/.env.example`.

| Service | Port | Role | Data store |
| :--- | :--- | :--- | :--- |
| api-gateway | 8080 | Edge proxy, path rewrite, rate limiting, client version gate (ADR-0018) | MongoDB, Redis |
| auth-service | 3002 | Signup/login, OTP and 2FA, password reset, account deletion, KYC/KYB/KYE docs, reviewer and account endpoints | MongoDB, Redis |
| chat-service | 3001 | WebSocket hub for job and ticket chat, live location fan-out, support tickets and attachments | MongoDB, Redis |
| notification-service | 3004 | SSE stream with replay, durable notification history, FCM push | MongoDB, Redis |
| user-service | 3003 | Services directory (2dsphere), jobs and dispatch, pricing, escrow, wallet, ledger, payouts, subscriptions, ratings | MongoDB, Redis |

- **Production chat is not `services/chat-service`.** `infrastructure/deploy/docker-compose.prod.yml` runs the weft port
  (`ghcr.io/omarmaarouf18/weft-saas-chat`, repo `omarmaarouf18/weft`) under the same service name (CHAT-WEFT2). A chat fix
  for production goes to weft and then to the pinned image. The local and staging stacks run `services/chat-service`.
- Tokens are signed with Ed25519 when `JWT_SIGNING_KEYS` is set (auth-service only) and verified with `JWT_PUBLIC_KEYS`.
  HS256 is accepted only while `JWT_ACCEPT_HS256=true`, or when no keys are set (CHAT-WEFT, `docs/DEPLOYMENT.md`).
- Real-time hubs fan out across replicas over Redis Pub/Sub and fall back to local-only delivery (ADR-0005).
- Rate limiters are Redis-backed and fail closed when Redis is unreachable (`shared/infra/ratelimit`).
- Edge Caddy blocks `/api/v1/admin/*` and `/admin/*` from external access (`infrastructure/deploy/Caddyfile`). The ops console domain (`kyc.logiclinkeg.tech`) has its own sign-in with an app code and token (not released yet); Caddy `basic_auth` stays until everyone has signed in with a code.
- Internal calls use mTLS plus `X-Internal-Token`. On the four routes the weft chat calls, a verified `chat-service` certificate replaces the token. The gateway listener verifies client certificates chaining to the internal CA (`servertls.Config`) when present, and strips `X-Internal-Token` from external client requests.
- Reviewer console requests on `saas-net` pass `X-Console-Client-IP`, trusted by the gateway only after `X-Internal-Token` check for auth-service rate limiting (`reviewerClientIP`).
- Version config store is MongoDB-backed (`gateway_db.platform_versions`) and fails closed on connection error in production (`openGatewayStores`, ADMIN-API-FIX). `/api/v1/admin/version-config` uses its own `X-Admin-Token` (`ADMIN_API_TOKEN`), not the internal token (SEC-02).
- HTTP endpoint table: [docs/APPLICATION_MAP.md](docs/APPLICATION_MAP.md), generated by `make docs`.
  Never hand-edit between the GENERATED markers.
- Decisions: [docs/adr/README.md](docs/adr/README.md) is the source of truth (ADR-0001 to ADR-0033; 0031 is reserved).
- Deploy: [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md), [docs/RUNBOOK.md](docs/RUNBOOK.md),
  [docs/STAGING.md](docs/STAGING.md), [docs/CI_CD_AND_HOOKS.md](docs/CI_CD_AND_HOOKS.md). When GitHub is down:
  [docs/runbooks/GITHUB-DOWN.md](docs/runbooks/GITHUB-DOWN.md).

## Feature status

Status words: **Done** (in code, tested), **Partial**, **Deferred** (by decision), **Proposed** (ADR only).

| Area | Status | Detail |
| :--- | :--- | :--- |
| Sign in with Google and Apple | Google: in production on Android; tried by the owner in the customer app, not yet in Console. Employees has no button, by decision. Apple and iPhone: done in code, off (#12) | SOCIAL-SIGN-IN, SOCIAL-ROLE-BY-APP, EMPLOYEES-NO-GOOGLE, [docs/runbooks/SOCIAL-SIGN-IN.md](docs/runbooks/SOCIAL-SIGN-IN.md) |
| Auth: signup, login, OTP via Resend, 2FA, email change | Done | `services/auth-service`, changelog new-features |
| Account deletion: closed at once, erased after 30 days, sign-in brings it back | Partial (public deletion page missing, #61) | ACCOUNT-DELETE |
| Sign-in restored on a new Android phone | Partial (server only, off until `RESTORE_KEY_*` is set, #63) | RESTORE-SIGN-IN |
| Two-phase password reset with reset token | Done | ADR-0026 |
| Account suspension and reviewer account directory | Done | ADR-0022 |
| KYC/KYB/KYE upload and review, reviewer console | Done | ADR-0021, ADR-0013, FE-OWNER-2b |
| Ops console v2 + admin API (overview, jobs, services moderation, subscriptions queue, audit, app versions, admin notifications) | Done | ADR-0023, ADMIN-API, ADMIN-API-FIX, [docs/api/ADMIN_API.md](docs/api/ADMIN_API.md) |
| Console staff levels, team page, ticket transfer, approval requests; admin access given on the server only | Done; the pinned chat image has it too | ADR-0033, CONSOLE-LEVELS-1, CONSOLE-TEAM-1, CONSOLE-TRANSFER-1, CONSOLE-APPROVALS-1, CONSOLE-ADMIN-1 |
| Console account and service profiles, custom roles, two-week overview comparison | Done | ADR-0033, CONSOLE-PROFILES-1, CONSOLE-OVERVIEW-1, CHAT-WEFT-ROLES. What each level may do: `shared/infra/reviewerauth/permission.go` |
| Console sign-in with authenticator app and token | Done (merged, not released) | ADR-0033 §8, CONSOLE-TOTP (#125); console in `kyc-reviewer-console` PR 11, release auth-service first |
| Admin announcements in the app | Done | In-app announcement tile, `AnnouncementDetailSheet`, deep links (FE-NOTIF-RENDER) |
| Services directory, owner config, geofence radius | Done | ADR-0014 |
| Service photos: encrypted volume on host + daily backup, multipart upload (cap 5 MB), JPEG/PNG magic bytes check ≤ 5 MB | Done | PROD-PHOTO-STORAGE, PUSH-BE, FE-BE-GAPS |
| Job model v2: recipient, address text, status history, pickup phase, ETA, saved addresses | Done | ADR-0028, JOB-MODEL-V2-ADR, JOB-V2-BE, FE-V2-CONSUME, FE-BE-GAPS |
| Saved addresses: customer profile (up to 10), label, address, note, coordinates | Done | FE-BE-GAPS, ADR-0028 §2.8 |
| Typed address required at booking (apps 2.1.0 and newer), building / floor / apartment | Done | ADDR-REQUIRED |
| Address and map pin tied together | Done | ADDR-PIN-LINK (#28) |
| Maps, address search, route line, road-distance price and quote | Done in code (no device check, #49) | ADR-0032, ADR-0006, [docs/api/GEO_API.md](docs/api/GEO_API.md), [docs/api/QUOTE_API.md](docs/api/QUOTE_API.md). Without a server key: typed addresses and straight-line prices |
| Expired-subscription closed status | Done | ADR-0024 |
| Working-hours out-of-service badge and booking gate | Done | ADR-0025 |
| Booking with sequential accept/decline cascade dispatch | Done | changelog new-features |
| Negotiable transport pricing (one-shot propose/respond) | Done | ADR-0006, ADR-0009 |
| Delivery/shipping GPS trail settlement and reconciliation; cash that is not the price is flagged (`cash_review`) | Done (no proof of delivery) | ADR-0007, COD-CASH-GUARD |
| Live employee map tracking | Done | ADR-0008 |
| Employee cancellation request, owner approval | Done | ADR-0027 |
| Escrow per job, wallet, ledger, owner payouts; no platform commission | Done | ADR-0002, ADR-0017, NO-COMMISSION |
| Payments other than cash on delivery | Deferred | See "Deferred by decision" below |
| Job and support-ticket chat, ticket attachments | Done | ADR-0005, ADR-0023 |
| Notifications: SSE with replay of missed events and heartbeats, app reconnects, history, read state | Done | `services/notification-service`, SSE-REPLAY, SSE-RECONNECT, QUICK-FIXES-1, NOTIF-CUSTOMER |
| Android push (FCM, per-device AR/EN): HTTP v1 dispatch, `qd_default` channel, permission prompt, structured deep link routing | Done (on-device delivery unverified) | PUSH-BE, PUSH-FCM, PUSH-L10N, FE-NOTIF-RENDER, [frontend/docs/PUSH.md](frontend/docs/PUSH.md) |
| App 2.0.0 redesign A only: all roles on redesign A, legacy screens/widgets removed | Done | FE-CLEANUP |
| Client app version gate: persistent Mongo-backed store, fail-closed, admin API, a download link per app | Done; enforcement not turned on yet (#7) | ADR-0018, ADMIN-API, ADMIN-API-FIX, FORCE-UPDATE |
| App updates without a store release (Shorebird, Dart code only) | Done; tried on the owner's Android phone, not on iPhone or a Google Play install | SHOREBIRD-1, [frontend/docs/SHOREBIRD.md](frontend/docs/SHOREBIRD.md) |
| App animations and the sign-in journey with the pigeon | Done | MOTION-1, AUTH-FLIGHT, LOGIN-SHORTEN |
| Release tooling: `make release` (GitHub and GitLab), deploy verification, automatic rollback to the last good version | Done | WF-RELEASE, CONTINUITY, DEPLOY-ROLLBACK, CADDY-CHECK, [docs/RELEASE.md](docs/RELEASE.md) |
| Off-host backups: encrypted daily off-host backup, systemd timer, verify, restore runbook | Done | OPS-BACKUP, OPS-BACKUP2, [docs/runbooks/BACKUP-RESTORE.md](docs/runbooks/BACKUP-RESTORE.md) |
| Release and deploy without GitHub | Done, one real takeover through GitLab on 2026-12-26 | CONTINUITY, [docs/runbooks/GITHUB-DOWN.md](docs/runbooks/GITHUB-DOWN.md) |
| Monitoring: host health check, a sign-in check as an ordinary user, critical and warning alerts, private Telegram bot, container logs in the journal | Done | OBS-MIN, ALERT-LEVELS, MONITOR-BOT, MONITOR-PROBE, [docs/runbooks/MONITORING.md](docs/runbooks/MONITORING.md) |
| Localization EN and Egyptian Arabic, RTL | Done | `frontend/lib/l10n/`, changelog localization-infrastructure |
| Frontend UX behaviour audit 2026-09 (62 findings) | Done | [docs/history/frontend/UI_UX_AUDIT_2026-09.md](docs/history/frontend/UI_UX_AUDIT_2026-09.md) |
| Frontend visual audit 2026-09 | Done (step V3 reverted) | [docs/history/frontend/UI_VISUAL_AUDIT_2026-09.md](docs/history/frontend/UI_VISUAL_AUDIT_2026-09.md) |
| Revoked tokens stay revoked when Redis loses its data | Done | REVOKE-GEN |
| One MongoDB user per service | Partial: in code; the owner switches production with [docs/runbooks/MONGO-USERS.md](docs/runbooks/MONGO-USERS.md) | MONGO-USERS (SEC-17) |
| Security hygiene A1–A6, frontend B1–B3 | Done | changelog security-fixes and bug-fixes |
| Server-side hardening P0 (SEC-01a/02/03/07, SEC-07b, OBS-01, BE-20) | Done | changelog security-fixes and bug-fixes |
| Workflow tooling WF-02 (push gate lock/delete-skip, commit/worktree helpers) | Done | changelog infrastructure, `docs/WORKFLOW.md` |
| Waddify rebrand (name, theme, icons) | Done in code (app 2.2.0+1) | ADR-0029; REBRAND-DOCS, REBRAND-NAME, REBRAND-ICON, REBRAND-THEME (Nile/Ink/Sand palette, rating stars kept gold, Readex Pro, `QdBrandMark`). Open: on-device check, release, owner items #59 (tracker #54) |
| Three client apps from one codebase: Waddify (customer), Waddify Console (owner), Waddify Employees (staff) | Done in code (3.0.0+1, Android) | ADR-0030, SPLIT-APPS: Android flavors `customer` / `console` / `employees` (`app.waddify`, `app.waddify.console`, `app.waddify.employees`), `APP_CLIENT` define, `X-App-Client` header, role gating with a wrong-app page, signup per app (none in Employees). Firebase apps registered. iOS flavors/schemes and bundle IDs added (STORE-PIPELINE). Open: iOS push, a minimum version per app, a full check on devices |
| Store testing pipeline: Google Play internal/closed + TestFlight internal/external for the three apps | Partial: builds reach Play internal testing and TestFlight; promotion never run | STORE-PIPELINE: Fastlane in `frontend/.github/workflows/store-*.yml` (mobile repo); push to `main` → Play internal + TestFlight internal, manual promote to closed; iOS signing via fastlane match (`waddify-ios-certificates`). Runbook [frontend/docs/STORE_TESTING.md](frontend/docs/STORE_TESTING.md) |
| Independent ("solo") driver accounts | Proposed | ADR-0019 |
| Female-only ride preference | Proposed | ADR-0020 |

Frontend screen-level status: [docs/frontend/STATUS.md](docs/frontend/STATUS.md).

## Deferred by decision

- **Payments**: only `cod` in production. `wallet` is accepted only in local/test with `ALLOW_TEST_PAYMENT_BYPASS=true`.
  Config refuses that flag for any `APP_ENV` other than `local` or `test`. Card/e-wallet gateways are placeholders. See ADR-0002.
- **Subscriptions**: subscription upgrade sets status to `pending_payment`; activation is executed by an admin via the ops console subscriptions queue upon payment verification.
- **Tokens in query strings**: kept for WebSocket, SSE and signed document/attachment URLs (browser API limits).
  Session-JWT endpoints accept `Authorization: Bearer` first.
- **CloudWatch shipping**: no batching — one `PutLogEvents` call per event, fed by a bounded queue (capacity 1000,
  single FIFO worker, drop counter); every security event is always also written as a structured stdout line
  (`shared/infra/handlerutil/security_logs.go`, OBS-01).
- **Rating edits**: not allowed. There is no update endpoint.
- **Object storage**: local disk behind the `storage.Storage` interface (`shared/infra/storage`). Encrypted volume mounted for production service photos and document storage; no S3 provider yet.
- **National ID text search**: not implemented. IDs exist only inside document images.
- **Cargo/goods category**: not planned for launch. The home screen shows Delivery, Ride (`transport`), Shipping.
- **Standalone courier profile screen**: not planned. Details render inline on the job status and map screens.

## Known open items

Re-checked against `logic-exploitation` on 2026-12-29, except items marked unverified. A number such as #17 is
a GitHub issue. Evidence is in the named worklogs.

Backend:
- XFF parsing takes the first entry: `ResolveClientIP` in `services/api-gateway/internal/iputil/iputil.go` splits on comma and returns `parts[0]`. Production is mitigated because Caddy's `reverse_proxy` overwrites incoming `X-Forwarded-For` with the remote client IP (`infrastructure/deploy/Caddyfile`, lines 21–34); the trusted-proxy-count decision remains open (ADR-level, #17).
- Dev-grade mTLS CA (`infrastructure/certs/generate-certs.sh`). Production needs a real internal CA (#23).
- Pricing uses the booking coordinates the app sends. The app ties the address to the pin (ADDR-PIN-LINK), but app versions
  before that, or a modified app, can still send a pair that disagrees. Speed plausibility caps at `MaxReasonableSpeedKmh = 150` (#28).
- The photo of a hidden or suspended service is still served to any signed-in user (OFF-MARKET-SERVICES).
- Changing `DOCUMENT_ENCRYPTION_KEY` does not re-encrypt the weft chat's attachments (`docs/runbooks/BACKUP-RESTORE.md`).
- chat-service reads `MONGO_INITDB_DATABASE`, not `CHAT_MONGO_DATABASE`, so the e2e cleanup never removes chat data (ACCOUNT-DELETE).
- The local gate only warns about called Go standard-library vulnerabilities; CI blocks on them (GO-1-26-11).
- On a VM without certificates, `deploy.yml` creates mTLS keys the containers cannot read (CONTINUITY).
- notification-service does not reconnect when it started without MongoDB; the monitor warns (MONITOR-PROBE).
- `LOG_LEVEL` is set for the services and read by none of them (MONITOR-PROBE).
- `GetJob`, `GetServiceByID`, `GetWallet`, `GetByEmail` and `GetByUsername` still read a database outage as "missing" (CODE-AUDIT-1).
- `TestSSEHub_FCMPushParallelDeliveryAndStaleTokenCleanup` has a data race in the test; fix it before `-race` goes into CI (COD-CASH-GUARD).
- The console has no name for the `cash_review` flag (`web/js/pages/jobs.js` in `kyc-reviewer-console`, COD-CASH-GUARD).

Frontend:
- Session tokens are sent as `*_token` fields (FE-DEEPLINK-IDS). The server must keep the old `_id` names until older apps are
  blocked by the version gate.
- The customer app asks for precise location, because its "my location" sets the pin that the price comes from. Google Play
  needs a declaration for that before the first upload or 2027-01-27 (#62).
- Installed apps older than SEC-WEFT-BACKPORT cannot change the email address: they do not send the password.
- A phone with an old side-loaded APK, signed with a debug key, must uninstall it once: new APKs use the upload key ([frontend/docs/STORE_TESTING.md](frontend/docs/STORE_TESTING.md)).
- Sentence-case migration of Title-Case EN strings: a proposal awaiting go (large golden churn, #18).
- Courier findings still open after the 2026-12 re-check (COURIER-RETRIAGE): rating the customer and chat from job history,
  the courier's own rating and net earnings (needs an owner decision), and withdrawing a cancellation request (needs a server route).
- A login in the same second as a password reset is rejected by design (SEC-07 same-second rule). The user logs in again.

Refactor backlog:
1. `CompleteJob` legacy fallback to `AssignedEmployeeLocation` for jobs with no `Destination` (pre-2026-09-17), in
   `jobs_settlement_handlers.go`. Its code comment points here. Remove it once the comment's one-off `db.jobs.count` query
   returns 0 (#44).
2. api-gateway's `/admin/version` handler still has its own copy of the reviewer verification call (SHARED-INFRA).
3. `TrackJob` alone is about 640 lines (SPLIT-JOBS).

## Standing working rules

These rules are not in `CLAUDE.md`. Rules that `CLAUDE.md` already states are not repeated here.

- Never force-push `logic-exploitation` or `main` without explicit per-instance human approval. If a push is
  rejected because of divergence, stop and report.
- Update `docs/APPLICATION_MAP.md` (`make docs`) in the same commit as any endpoint add, remove, rename or
  auth change. Check methods and permissions against the handler code, and never leave a TODO.
- Reference integrity: when you delete, rename or materially change a file, endpoint or component, fix every
  reference in `docs/` and this file in the same commit.
- CI parity: any check added to `.github/workflows/ci.yml` goes into `.githooks/pre-push` in the same commit,
  and the reverse.
- gosec runs unfiltered (dev build, rules G704/G705/G706). Fix real findings. A false positive needs a
  `#nosec`/`//nolint:gosec -- <reason>` on that exact line. Never narrow the scan.
- A new external dependency in `shared/infra` needs `go mod tidy && go build ./...` in every importing service
  and a no-cache Docker rebuild before the change is done.
- Every pass/fail claim says where it ran: local, GitHub Actions, or both.
- Before building a frontend feature on a backend contract, grep that the contract exists. If it does not, stop
  and report.
- Parallel sessions each get their own MongoDB and Redis containers. Transport errors against a shared local stack
  look like code flakes.
- Every `.dart` file under `frontend/lib/` screens, providers and models must be listed in
  `docs/frontend/STATUS.md` (checked by `make docs-check`).
- Keep this file current. Feature status and open items must match the code.

## Pointers

- Docs index: [docs/README.md](docs/README.md)
- History of this file to 2026-09, word for word: [docs/history/AI_CONTEXT-full-2026-09.md](docs/history/AI_CONTEXT-full-2026-09.md)
- Change history by category: [docs/changelog/](docs/changelog/)
- Frontend: [docs/frontend/STATUS.md](docs/frontend/STATUS.md), [frontend/README.md](frontend/README.md)
