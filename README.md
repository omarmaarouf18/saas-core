# Quick Delivery

## Developer Setup (Required After Cloning)

After cloning this repository, run the following command once to activate the
pre-push git hook that enforces formatting, changelog SHA validity, and
build/vet/test checks before every push:

```bash
make setup
```

This sets `core.hooksPath` to `.githooks/` in your local git config. The hook
lives at `.githooks/pre-push` and is tracked in the repo so it stays up to date
with pulls. You can also run the same checks manually at any time via `make ci`.

For instructions on connecting Flutter apps running on physical devices, Android emulators, or iOS simulators to the local Docker Compose backend, consult [frontend/CONNECTING_TO_BACKEND.md](frontend/CONNECTING_TO_BACKEND.md).

## Manual KYC Approval Process (Ops Runbook)

Reviewers approve and reject documents in the operations console (`kyc-reviewer-console`, manager level and up). The app has no approval endpoint, on purpose. The steps below are the fallback for a local stack, or when the console is down.

### Method 1: Using the Ops CLI Tool (Recommended)
We provide a safe, validated CLI tool to manage owner KYC documents. The tool looks up the user by email, verifies that their role is owner, checks that their current KYC status is exactly `pending_super_admin_approval`, and prompts for confirmation before applying changes.

```bash
# To approve an owner's KYC status:
MONGO_URI=mongodb://localhost:27017 go run ./services/auth-service/cmd/approve-kyc --email=owner@example.com --action=approve

# To reject an owner's KYC status:
MONGO_URI=mongodb://localhost:27017 go run ./services/auth-service/cmd/approve-kyc --email=owner@example.com --action=reject --reason="Documents are blurry"

# Scripted/Non-interactive bypass (using --yes flag):
MONGO_URI=mongodb://localhost:27017 go run ./services/auth-service/cmd/approve-kyc --email=owner@example.com --action=approve --yes
```

### Method 2: Manual Database Updates (Fallback)
If the CLI tool is unavailable, approvals can be handled manually by an operations engineer directly in the database.

* **Database**: `auth_db` (`AUTH_MONGO_DATABASE`)
* **Collection**: `users`
* **KYC Status Field**: `kyc_status`
* **Approved Value**: `"approved"`
* **Pending Value**: `"pending_super_admin_approval"`

#### Step-by-Step Approval Instructions
1. **Access the MongoDB database instance** (e.g., via `mongosh` or your database admin tool).
2. **Switch to the auth database**:
   ```javascript
   use auth_db;
   ```
3. **Locate the owner account** by their registration email (or ID) to verify they exist and their current status is `pending_super_admin_approval`:
   ```javascript
   db.users.find({ email: "owner@example.com" });
   ```
4. **Approve the owner** by updating the `kyc_status` field to `"approved"`:
   ```javascript
   db.users.updateOne(
     { email: "owner@example.com" },
     { $set: { kyc_status: "approved" } }
   );
   ```
5. **Verify the update** succeeded:
   ```javascript
   db.users.find({ email: "owner@example.com" });
   // Expected output includes: "kyc_status": "approved"
   ```

*Note: Once approved, the owner will be unblocked from creating services, posting/tracking jobs, and other restricted platform actions.*

---

## Manual Tenant Subscription Activation Process (Ops Runbook)

To prevent unverified upgrades and unauthorized access to premium features, transitioning a tenant's subscription to the `"paid"` tier is deliberately **not** automated or self-service via the API. Upgrades are requested in the app (which flags the subscription as `"pending_payment"`), and a manager activates them in the console's subscriptions queue, with a reason, once the payment is confirmed. The database steps below are the fallback, and leave no audit record.

### MongoDB Configuration Details
* **Database**: `user_db` (`USER_MONGO_DATABASE`)
* **Collection**: `subscriptions`
* **Subscription Tier Field**: `tier`
* **Paid Value**: `"paid"`
* **Pending Payment Value**: `"pending_payment"`

---

### Step-by-Step Activation Instructions

1. **Access the MongoDB database instance** (e.g., via `mongosh` or your database admin tool).
2. **Switch to the user service database**:
   ```javascript
   use user_db;
   ```
3. **Locate the tenant subscription** by their tenant ID to verify their current status is `pending_payment`:
   ```javascript
   db.subscriptions.find({ tenant_id: "tenant_owner_id" });
   ```
4. **Activate the paid tier** by updating the `tier` field to `"paid"`:
   ```javascript
   db.subscriptions.updateOne(
     { tenant_id: "tenant_owner_id" },
     { $set: { tier: "paid" } }
   );
   ```
5. **Verify the update** succeeded:
   ```javascript
   db.subscriptions.find({ tenant_id: "tenant_owner_id" });
   // Expected output includes: "tier": "paid"
   ```

---

## Console Staff Onboarding (Ops Runbook)

Console staff are `support`, `manager` or `admin` ([ADR-0033](docs/adr/0033-console-staff-levels.md)). An admin adds and stops them, changes their level and renews their 90-day tokens on the console's team page.

The first admin, and an admin when nobody can sign in any more, comes from the `onboard-reviewer` command. In production it is inside the auth-service container ([docs/DEPLOYMENT.md](docs/DEPLOYMENT.md), "Console staff levels"). Against a local stack:

```bash
MONGO_URI="mongodb://localhost:27017" go run ./services/auth-service/cmd/onboard-reviewer --id=reviewer_omar --name="Omar Maarouf" --role=admin
```

It asks for confirmation (`--yes` skips that) and shows the token **once**. Hand it over out-of-band. A lost or expired token is replaced with `--renew-token --id=<reviewer-id>`.

---

## Client Features & Capability Overview

One Flutter codebase (`frontend/`) builds three apps ([ADR-0030](docs/adr/0030-three-client-apps-from-one-codebase.md)). Page-level status: [docs/frontend/STATUS.md](docs/frontend/STATUS.md).

*   **Waddify (customers)**: service directory, booking with a typed address and a price quote, price negotiation for rides, live order tracking with the road route, chat, ratings, support tickets, and sign-in with Google or Apple when configured.
*   **Waddify Console (owners)**: today's overview, orders, payment review, team and fleet map, service setup, activity log, wallet, and plan.
*   **Waddify Employees (couriers)**: job offers, the current job with live location, price negotiation, cash collection, and job history.
*   **Reviewer / Admin Role**: *Excluded from consumer app per [ADR-0013](docs/adr/0013-support-agent-console-as-separate-client-application.md)*. Administrative review tools, KYB/KYE queues, and support ticket resolution are intentionally separated into the operations console (`kyc-reviewer-console`) to prevent information leakage via mobile binary decompilation.

---

## Documentation Index

The following documentation resources map the Quick Delivery platform architecture and guidelines:

### Core & Backend
*   **[AI_CONTEXT.md](AI_CONTEXT.md)** — The primary source of truth detailing the current project state, implementation roadmap, and immediate next steps.
*   **[CLAUDE.md](CLAUDE.md)** — Core development policies and guides, including this project's auto-commit policy.
*   **[DESIGN.md](DESIGN.md)** — High-level system design, data schema models, and microservice communication patterns.
*   **[docs/history/IMPLEMENTATION.md](docs/history/IMPLEMENTATION.md)** — Tech stack specifications, checklists, and manual verification procedures.
*   [docs/APPLICATION_MAP.md](docs/APPLICATION_MAP.md) — Detailed API endpoints, inter-service HTTP routes, and user/system interaction flowcharts.
*   [docs/REPOSITORY_MAP.md](docs/REPOSITORY_MAP.md) — Dedicated onboarding map of the 4-repository ecosystem, pipeline triggers, PAT secret scopes, and operational runbooks.
*   [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) — Production deployment guide, VPS requirements, reverse proxy setup, and two-repo architecture.
*   **[docs/CI_CD_AND_HOOKS.md](docs/CI_CD_AND_HOOKS.md)** — Comprehensive breakdown of local Git hooks, GitHub Actions CI, and GHCR build/publish workflows.
*   **[docs/RUNBOOK.md](docs/RUNBOOK.md)** — Release and server deployment runbook for merging, CI/CD triggering, VPS setup, and rollback procedures.
*   **[docs/adr/README.md](docs/adr/README.md)** — Architectural Decision Records (ADRs) index capturing system decisions, escrow boundaries, mTLS, and multi-repo architectures.
*   **[docs/history/BUSINESS_LOGIC_AUDIT.md](docs/history/BUSINESS_LOGIC_AUDIT.md)** — Formal audit report documenting confirmed business-logic findings (COD race condition & escrow calculations), verified-sound mechanisms, and audit scope limits.
*   **[docs/changelog/README.md](docs/changelog/README.md)** — Index of categorized changelogs (Security Fixes, New Features, Infrastructure, Bug Fixes, and Documentation updates).

### Frontend (Flutter Client)
*   **[frontend/README.md](frontend/README.md)** — Practical developer-facing setup, run instructions, and target platform build scripts.
*   **[frontend/CONNECTING_TO_BACKEND.md](frontend/CONNECTING_TO_BACKEND.md)** — Per-platform network setup guide for connecting emulators and physical devices to the local backend.
*   **[docs/frontend/STATUS.md](docs/frontend/STATUS.md)** — Current frontend phase completion progress and verified client capabilities.
*   **[docs/frontend/BRAND_IDENTITY.md](docs/frontend/BRAND_IDENTITY.md)** — Brand identity guidelines, color personality rationale, QD logo specs, voice & tone, and competitor benchmarks.
*   **[docs/frontend/DESIGN_SYSTEM.md](docs/frontend/DESIGN_SYSTEM.md)** — Comprehensive frontend design system specification, design token reference, component catalog, composition patterns, and tracked design debt backlog.
*   **[docs/history/frontend/UI_UX_ENTERPRISE_ROADMAP.md](docs/history/frontend/UI_UX_ENTERPRISE_ROADMAP.md)** — Phased roadmap for enterprise UI/UX polish, motion standardization, state polish, and multi-device QA.
*   **[docs/frontend/ARCHITECTURE.md](docs/frontend/ARCHITECTURE.md)** — Technical design specifications of the client, state managers, directory layouts, and socket subscribers.
*   **[frontend/docs/CI_CD.md](frontend/docs/CI_CD.md)** — Hot-swap sync pipeline mirroring `frontend/` to the standalone `quick-delivery-mobile` repo and its automated APK build/artifact workflow, including troubleshooting for common sync/build failures.



