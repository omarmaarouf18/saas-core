# Quick Delivery SaaS Platform — Repository & Deployment Map

> [!NOTE]
> This document maps the repositories, the pipelines between them and the operator commands. It must be updated whenever GitHub Action workflow triggers, repository structures, or secret scopes are modified.

---

## 1. Architectural Flowchart & Pipeline Triggers

The platform lives in six GitHub repositories and one production VM (`quickdelivery-vm`):

| Repository | Holds | Reaches production by |
| :--- | :--- | :--- |
| `saas-core` | Go services, Flutter apps, infrastructure files, docs | `build-and-publish.yml` on push to `main` |
| `weft` | The realtime engine, and the production chat service (`ports/saas-chat`) | The `weft-saas-chat` image tag and digest pinned in `infrastructure/deploy/docker-compose.prod.yml` |
| `kyc-reviewer-console` | The staff console | `KYC_CONSOLE_IMAGE_TAG` in the VM's `.env` |
| `saas-core-deploy` | Production `docker-compose.yml`, `Caddyfile`, `deploy.yml` (all synced from saas-core) | The runner on the VM, on push to `main` |
| `quick-delivery-mobile` | Mirror of `frontend/`; never edit it directly | `build-apk.yml` publishes the APKs |
| `logiclink` | Company website (Vercel) | Its own Vercel deploys; gets `app-release.json` from `build-apk.yml` |

A GitLab copy of saas-core can test, build and deploy when GitHub is down: [runbooks/GITHUB-DOWN.md](runbooks/GITHUB-DOWN.md).

> [!NOTE]
> **Client Application Repositories & Scoping**: Per [ADR-0013](adr/0013-support-agent-console-as-separate-client-application.md), [ADR-0021](adr/0021-kyc-kyb-kye-reviewer-console.md), [ADR-0022](adr/0022-account-suspension-and-reviewer-directory.md), [ADR-0023](adr/0023-modular-ops-console-expansion.md), and [ADR-0033](adr/0033-console-staff-levels.md), reviewer and administrative capabilities are strictly excluded from `frontend/` (`quick-delivery-mobile`). A standalone Reviewer & Operations Console exists at `omarmaarouf18/kyc-reviewer-console` (port 8090, `kyc.logiclinkeg.tech`), with 14 pages: Overview, Approval requests, Verification, Accounts, Jobs, Services moderation, Disputes, Subscriptions, Tickets, Payouts, Audit, App versions, Notifications, and Team. Staff see the pages of their level: support, manager or admin (see [docs/api/ADMIN_API.md](api/ADMIN_API.md)).

```mermaid
flowchart TD
    subgraph Monorepo["Primary Monorepo: omarmaarouf18/saas-core"]
        SC_DEV["Active Dev Branch: logic-exploitation"]
        SC_MAIN["Stable Deploy Branch: main"]
        SC_FE["Frontend Source: frontend/**"]
        SC_GO["Go Microservices Source: services/**"]
    end

    subgraph Workflows["GitHub Actions Workflows (saas-core)"]
        WF_BUILD["build-and-publish.yml\n(Triggers on push to main)"]
        WF_SYNC["sync-mobile-frontend.yml\n(Triggers on push to main only\ntouching frontend/**)"]
    end

    subgraph GHCR["GitHub Container Registry (ghcr.io)"]
        IMG_GATEWAY["saas-core-api-gateway:${SHA} / :latest"]
        IMG_AUTH["saas-core-auth-service:${SHA} / :latest"]
        IMG_CHAT["weft-saas-chat:sha-*\n(built in the weft repo)"]
        IMG_CONSOLE["kyc-reviewer-console:SHA\n(built in the console repo)"]
        IMG_NOTIF["saas-core-notification-service:${SHA} / :latest"]
        IMG_USER["saas-core-user-service:${SHA} / :latest"]
    end

    subgraph DeployRepo["VPS Deployment Repo: omarmaarouf18/saas-core-deploy"]
        COMPOSE_FILE["docker-compose.yml\n(Updated with new image tags)"]
        CADDYFILE["Caddyfile"]
        WF_DEPLOY["deploy.yml\n(self-hosted runner on the VM)"]
        ENV_EXAMPLE[".env.example"]
    end

    subgraph MobileRepo["Mobile Application Repo: omarmaarouf18/quick-delivery-mobile"]
        WF_APK["build-apk.yml\n(Triggers on push to main)"]
        RELEASE_APK["GitHub Releases\n(tag app-release-SHA, three apps)"]
    end

    subgraph WebRepo["Marketing Website Repo: omarmaarouf18/logiclink"]
        VERCEL["Vercel Hosted Web App\n(logiclinkeg.tech)"]
        APP_RELEASE_JSON["app-release.json\n(Live download link metadata)"]
    end

    subgraph TargetVM["Production VPS Target: quickdelivery-vm"]
        DOCKER_ENGINE["Docker Engine & Compose"]
        RUNNING_STACK["Running Stack (saas-caddy + 5 services + staff console + Mongo + Redis)"]
    end

    SC_DEV -->|"make release"| SC_MAIN
    SC_MAIN -->|"Push to main"| WF_BUILD
    SC_FE -->|"Git Subtree Split"| WF_SYNC

    WF_BUILD -->|"Builds & Publishes"| GHCR
    WF_BUILD -->|"Syncs the deploy files via GitHub App token"| DeployRepo

    WF_SYNC -->|"Force-pushes subtree via GitHub App token"| MobileRepo
    MobileRepo -->|"Compiles APK"| WF_APK
    WF_APK -->|"Publishes Release"| RELEASE_APK
    WF_APK -->|"Updates app-release.json via GitHub App token"| WebRepo

    DeployRepo -->|"deploy.yml: pre-flight, pull, up, health check"| TargetVM
    GHCR -->|"Pulls images"| TargetVM
```

---

## 2. Secrets

Cross-repository pushes use short-lived tokens of the GitHub App `quick-delivery-automation` ([ADR-0010](adr/0010-separate-repos-for-deployment-artifacts.md)). Every Actions secret, where it is stored and which workflow uses it: [CI_CD_AND_HOOKS.md §6](CI_CD_AND_HOOKS.md#6-secrets-inventory).

---

## 3. Branch Strategy & Production Gate Warnings

The repository enforces a strict two-tier branch safety model:

1. **Active Development Branch (`logic-exploitation`)**:
   - All feature implementation, bug fixes, documentation, and local testing occur on `logic-exploitation`.
   - Pushes to `logic-exploitation` do NOT trigger any mobile sync or release automation. Only merging into `main` triggers `sync-mobile-frontend.yml`. To manually test a sync from a feature branch, use `workflow_dispatch` explicitly (`gh workflow run sync-mobile-frontend.yml --ref logic-exploitation`) — this must be a deliberate manual action, never automatic.
   - > [!WARNING]
     > **No Automatic Production Deployment**: Commits pushed exclusively to `logic-exploitation` **NEVER** trigger Docker image builds or deployment tag updates in `saas-core-deploy`. Development work on `logic-exploitation` will not reach the production VPS (`quickdelivery-vm`) until it is released to `main` with `make release`.

2. **Production Deployment Branch (`main`)**:
   - `main` represents the stable, deployable state of the platform.
   - Pushing or merging changes into `main` automatically triggers `build-and-publish.yml` in GitHub Actions, which builds production multi-stage Docker images (`ghcr.io`), publishes them with the commit SHA tag, and updates `saas-core-deploy/docker-compose.yml`.

---

## 4. Day-to-Day Operator Runbook & Verification Commands

### 4.1 Releasing `logic-exploitation` to `main` (Promoting a Release)
Release promotion is managed via `make release` (see [docs/RELEASE.md](RELEASE.md)), which verifies that the tree is clean, both GitHub gates are green on that commit, then fast-forwards `origin/main` to it.

There is no manual alternative: the hooks block a push from `main`.

### 4.2 Automated Release Flow & Production Deployment (`quickdelivery-vm`)
1. **Backend Service Deployment**: When `main` is updated, GitHub Actions workflow `build-and-publish.yml` compiles multi-stage production Docker images, pushes them to GitHub Container Registry (`ghcr.io/omarmaarouf18/saas-core-*:<sha>`), and commits updated image tags to `omarmaarouf18/saas-core-deploy:main`. This triggers `deploy.yml` on the self-hosted runner (`saas-vm-runner`) on `quickdelivery-vm`.
2. **Mobile App Release Pipeline**: When commits touching `frontend/**` land on `main`, `sync-mobile-frontend.yml` splits the `frontend/` subtree and pushes to `omarmaarouf18/quick-delivery-mobile:main`. That repository's `build-apk.yml` compiles release APKs (universal + split ABIs), creates a GitHub Release `app-release-<sha>`, and updates `app-release.json` in `omarmaarouf18/logiclink` (Vercel marketing site at `logiclinkeg.tech`) with the latest APK download URL. (Internal pipeline steps in `quick-delivery-mobile` and `logiclink` are unverified here).

Per [ADR-0015](adr/0015-strict-cd-preflight-validation.md) and OPS-HARDEN:
- Caddy runs as a compose-managed service (`saas-caddy`), using `infrastructure/deploy/Caddyfile` and persisting TLS certificates across deployments via the external `caddy_data` volume. Caddy is never started by hand.
- The API Gateway (`api-gateway`) has no published host port. All external traffic terminates at Caddy (ports 80/443). Internal health checks from the VM host execute inside the container: `docker exec saas-api-gateway curl -sk https://localhost:8080/health`.
- The admin API (`/api/v1/admin/*`, version configuration) returns `404` at Caddy edge and is strictly accessible from the VM host via `docker exec saas-api-gateway` with `X-Admin-Token`.
- The pipeline executes strict pre-flight environment checks (`--check-env`), `docker compose pull`, `docker compose up -d --remove-orphans`, health checks across all services, and automated health-gated rollback on failure.

#### Manual Fallback (if runner is offline or undergoing maintenance)
```bash
ssh deploybot@quickdelivery-vm
cd /home/deploybot/actions-runner/_work/saas-core-deploy/saas-core-deploy
git pull origin main
docker compose pull
docker compose up -d --remove-orphans
docker exec saas-api-gateway curl -sk https://localhost:8080/health
```

*Note: For internal mTLS certificate regeneration, ensure `openssl x509 -req` includes `-copy_extensions copy` to preserve Subject Alternative Name (SAN) extensions (see [DEPLOYMENT.md §5.3](DEPLOYMENT.md#step-53-generate-internal-mtls-certificates)).*

### 4.3 Verifying Currently Deployed Image & Commit SHA
To inspect the exact container image tag active on the server:
```bash
docker inspect saas-api-gateway --format '{{.Config.Image}}'
```
Expected output: `ghcr.io/omarmaarouf18/saas-core-api-gateway:<40-char-sha>`

### 4.4 Incident Triage Matrix

| Failure Symptom | Primary Inspection Surface | Diagnostic Step / Command | Resolution Path |
| :--- | :--- | :--- | :--- |
| **OTP Emails / SMS Not Arriving** | `auth-service` Container Logs | `docker compose logs -f auth-service` | Verify `RESEND_API_KEY` and `RESEND_FROM_EMAIL` are configured in `.env`. Confirm Resend API domain status is verified. |
| **Public Domain Not Resolving / HTTP 502 / Connection Refused** | `saas-caddy` Container Status & Logs | `docker compose ps caddy` <br> `docker compose logs -f caddy` | Ensure `saas-caddy` container is running (see [DEPLOYMENT.md §10.5](DEPLOYMENT.md#105-missing-or-orphaned-saas-caddy-container-causing-public-domain-outage)). Confirm `Caddyfile` reverse_proxy target is `api-gateway:8080` over `saas-net`. |
| **Production Containers Not Updating After Push** | GitHub Actions `build-and-publish.yml` Log & `saas-core-deploy` Commits | Check [GitHub Actions Runs](https://github.com/omarmaarouf18/saas-core/actions) and [saas-core-deploy Commits](https://github.com/omarmaarouf18/saas-core-deploy/commits/main) | Verify the commit reached `main` (not `logic-exploitation` alone). Ensure GitHub App credentials (`APP_ID` and `APP_PRIVATE_KEY`) are valid. Run `docker compose pull` on the host. |

---

## 5. Monorepo Shared Dependency Constraint (`shared/infra` — Finding #9)

The shared infrastructure utilities (`shared/infra`, containing `jwtutil`, `handlerutil`, `resilience`, `tlsutil`, etc.) are linked via local relative paths across all microservice Go modules:
```go
replace github.com/project/shared/infra => ../../shared/infra
```

### 5.1 Accepted Architecture & Extraction Guidance
- **Relative Path Resolution**: `shared/infra` is resolved strictly via relative filesystem paths within this monorepo.
- **Service Extraction Rule**: If any microservice is ever copied or extracted into a separate application repository, `shared/infra` **must be copied alongside it** under the relative path expected by `go.mod`. There is currently no versioned or published module distribution mechanism (such as a standalone Git repository or private Go module proxy).

### 5.2 Known Maintenance Risk & Mitigation
- > [!WARNING]
  > **No Automated Security/Fix Propagation Across External Applications**: Any future bug fix, performance optimization, or security hardening applied to `shared/infra` within `saas-core` (e.g. security fixes to `jwtutil`, rate limiters, or TLS helpers) will **NOT** automatically propagate to any copied instance in external repositories.
  > Whoever maintains an extracted service in a separate application is solely responsible for manually re-syncing `shared/infra`. No automated tooling exists to detect or alert on code drift across standalone copies.

### 5.3 Long-Term Modularization Trigger
- **Accepted Tradeoff**: This relative-path monorepo coupling is a deliberate, accepted architectural tradeoff for the current single-monorepo deployment model.
- **Future Re-evaluation Trigger**: Publishing `shared/infra` as a standalone, versioned Go module (in its own dedicated repository or via a private module registry) remains the correct long-term fix. This transition should be formally revisited if/when 3 or more independent applications depend on extracted instances of `shared/infra`.
